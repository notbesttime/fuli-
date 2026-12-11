package service

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/tigerowo/infinite-canvas/config"
	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
	"golang.org/x/crypto/bcrypt"
)

func normalizeCredits(value float64) float64 {
	return math.Round(value*10000) / 10000
}

// normalizeBillingCredits 计费用取整：按百万分之一为单位（等价 New API 的整数 quota），避免小额调用被舍成 0。
func normalizeBillingCredits(value float64) float64 {
	return math.Round(value*1000000) / 1000000
}

type TokenClaims struct {
	UserID   string         `json:"userId"`
	Username string         `json:"username"`
	Role     model.UserRole `json:"role"`
	jwt.RegisteredClaims
}

type userExtra struct {
	LinuxDo any `json:"linuxDo,omitempty"`
}

func EnsureDefaultAdmin() error {
	if strings.TrimSpace(config.Cfg.AdminUsername) == "" || strings.TrimSpace(config.Cfg.AdminPassword) == "" {
		return nil
	}
	WarnDefaultSecurityConfig()
	hasAdmin, err := repository.HasAdmin()
	if err != nil || hasAdmin {
		return err
	}
	hash, err := hashPassword(config.Cfg.AdminPassword)
	if err != nil {
		return err
	}
	_, err = repository.SaveUser(model.User{
		ID:        newID("user"),
		Username:  strings.TrimSpace(config.Cfg.AdminUsername),
		Password:  hash,
		Role:      model.UserRoleAdmin,
		Status:    model.UserStatusActive,
		CreatedAt: now(),
		UpdatedAt: now(),
	})
	return err
}

// registerBonusCredits 新用户注册赠送的算力点。
const registerBonusCredits = 0.1

func Register(username string, password string, email string, code string) (model.AuthSession, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return model.AuthSession{}, err
	}
	normalizedSettings := normalizeSettings(settings)
	if normalizedSettings.Public.Auth.AllowRegister != nil && !*normalizedSettings.Public.Auth.AllowRegister {
		return model.AuthSession{}, safeMessageError{message: "当前未开放注册"}
	}
	username = strings.TrimSpace(username)
	if strings.ContainsAny(username, " \t\r\n") {
		return model.AuthSession{}, safeMessageError{message: "用户名不能包含空格"}
	}
	if username == "" || password == "" {
		return model.AuthSession{}, safeMessageError{message: "用户名和密码不能为空"}
	}
	if _, ok, err := repository.GetUserByUsername(username); err != nil || ok {
		if err != nil {
			return model.AuthSession{}, err
		}
		return model.AuthSession{}, safeMessageError{message: "用户名已存在"}
	}
	// 配置了邮件通道时，注册必须通过邮箱验证码。
	email = normalizeEmail(email)
	if SMTPConfigured() {
		if !validEmail(email) {
			return model.AuthSession{}, safeMessageError{message: "请输入有效的邮箱地址"}
		}
		if _, ok, err := repository.GetUserByEmail(email); err != nil {
			return model.AuthSession{}, err
		} else if ok {
			return model.AuthSession{}, safeMessageError{message: "该邮箱已绑定账号"}
		}
		if err := VerifyEmailCode(email, "register", code); err != nil {
			return model.AuthSession{}, err
		}
	}
	hash, err := hashPassword(password)
	if err != nil {
		return model.AuthSession{}, err
	}
	user, err := repository.SaveUser(model.User{
		ID:        newID("user"),
		Username:  username,
		Password:  hash,
		Email:     email,
		Role:      model.UserRoleUser,
		Group:     model.DefaultUserGroup,
		Status:    model.UserStatusActive,
		Credits:   registerBonusCredits,
		CreatedAt: now(),
		UpdatedAt: now(),
	})
	if err != nil {
		return model.AuthSession{}, err
	}
	if registerBonusCredits > 0 {
		if _, logErr := repository.SaveCreditLog(model.CreditLog{
			ID:        newID("credit"),
			UserID:    user.ID,
			Type:      model.CreditLogTypeRegister,
			Amount:    registerBonusCredits,
			Balance:   registerBonusCredits,
			Remark:    "注册赠送",
			CreatedAt: now(),
		}); logErr != nil {
			log.Printf("record register bonus failed: user=%s err=%v", user.ID, logErr)
		}
	}
	if SMTPConfigured() {
		if err := consumeEmailCode(email, "register"); err != nil {
			return model.AuthSession{}, err
		}
	}
	return newSession(user)
}

// ResetPassword 通过绑定邮箱的验证码重置密码，无需用户名。
func ResetPassword(email, code, newPassword string) error {
	if !SMTPConfigured() {
		return safeMessageError{message: "邮件通道未配置，请联系管理员"}
	}
	if newPassword == "" {
		return safeMessageError{message: "新密码不能为空"}
	}
	email = normalizeEmail(email)
	if !validEmail(email) {
		return safeMessageError{message: "请输入有效的邮箱地址"}
	}
	user, ok, err := repository.GetUserByEmail(email)
	if err != nil {
		return err
	}
	if !ok {
		return safeMessageError{message: "该邮箱未绑定账号"}
	}
	if err := VerifyEmailCode(email, "recover", code); err != nil {
		return err
	}
	hash, err := hashPassword(newPassword)
	if err != nil {
		return err
	}
	user.Password = hash
	user.UpdatedAt = now()
	if _, err := repository.SaveUser(user); err != nil {
		return err
	}
	return consumeEmailCode(email, "recover")
}

func Login(username string, password string) (model.AuthSession, error) {
	username = strings.TrimSpace(username)
	user, ok, err := repository.GetUserByUsername(username)
	if err != nil {
		return model.AuthSession{}, err
	}
	if !ok {
		email := normalizeEmail(username)
		if validEmail(email) {
			user, ok, err = repository.GetUserByEmail(email)
			if err != nil {
				return model.AuthSession{}, err
			}
		}
	}
	if !ok || bcrypt.CompareHashAndPassword([]byte(user.Password), []byte(password)) != nil {
		return model.AuthSession{}, safeMessageError{message: "用户名/邮箱或密码错误"}
	}
	if user.Status == model.UserStatusBan {
		return model.AuthSession{}, safeMessageError{message: "账号已被禁用"}
	}
	normalizeUserDefaults(&user)
	user.LastLoginAt = now()
	user.UpdatedAt = now()
	user, err = repository.SaveUser(user)
	if err != nil {
		return model.AuthSession{}, err
	}
	return newSession(user)
}

func LinuxDoAuthorizeURL(r *http.Request, redirect string) (string, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return "", err
	}
	settings = normalizeSettings(settings)
	linuxDo := settings.Private.Auth.LinuxDo
	if !settings.Public.Auth.LinuxDo.Enabled {
		return "", safeMessageError{message: "Linux.do 登录未开启"}
	}
	if strings.TrimSpace(linuxDo.ClientID) == "" || strings.TrimSpace(linuxDo.ClientSecret) == "" {
		return "", safeMessageError{message: "Linux.do 登录未配置"}
	}
	values := url.Values{}
	values.Set("client_id", linuxDo.ClientID)
	values.Set("redirect_uri", linuxDoRedirectURI(r))
	values.Set("response_type", "code")
	values.Set("scope", "read")
	values.Set("state", base64.RawURLEncoding.EncodeToString([]byte(redirect)))
	return config.Cfg.LinuxDoAuthorizeURL + "?" + values.Encode(), nil
}

func LoginWithLinuxDo(r *http.Request, code string, state string) (model.AuthSession, string, error) {
	redirect := decodeState(state)
	settings, err := repository.GetSettings()
	if err != nil {
		return model.AuthSession{}, redirect, err
	}
	settings = normalizeSettings(settings)
	linuxDo := settings.Private.Auth.LinuxDo
	if !settings.Public.Auth.LinuxDo.Enabled {
		return model.AuthSession{}, redirect, safeMessageError{message: "Linux.do 登录未开启"}
	}
	token, err := linuxDoAccessToken(r, code, linuxDo)
	if err != nil {
		return model.AuthSession{}, redirect, err
	}
	profile, err := linuxDoProfile(token)
	if err != nil {
		return model.AuthSession{}, redirect, err
	}
	linuxDoID := fmt.Sprint(profile.ID)
	if strings.TrimSpace(linuxDoID) == "" || linuxDoID == "0" {
		return model.AuthSession{}, redirect, safeMessageError{message: "Linux.do 用户信息无效"}
	}
	user, ok, err := repository.GetUserByLinuxDoID(linuxDoID)
	if err != nil {
		return model.AuthSession{}, redirect, err
	}
	if !ok {
		if settings.Public.Auth.AllowRegister != nil && !*settings.Public.Auth.AllowRegister {
			return model.AuthSession{}, redirect, safeMessageError{message: "当前未开放注册"}
		}
		user = model.User{
			ID:          newID("user"),
			Username:    linuxDoUsername(profile.Username, linuxDoID),
			DisplayName: strings.TrimSpace(profile.Name),
			AvatarURL:   linuxDoAvatar(profile.AvatarTemplate),
			Role:        model.UserRoleUser,
			Group:       model.DefaultUserGroup,
			LinuxDoID:   linuxDoID,
			Status:      model.UserStatusActive,
			CreatedAt:   now(),
		}
	} else if user.Status == model.UserStatusBan {
		return model.AuthSession{}, redirect, safeMessageError{message: "账号已被禁用"}
	}
	user.DisplayName = firstNonEmpty(profile.Name, user.DisplayName)
	user.AvatarURL = firstNonEmpty(linuxDoAvatar(profile.AvatarTemplate), user.AvatarURL)
	user.LastLoginAt = now()
	user.UpdatedAt = now()
	extra, _ := json.Marshal(userExtra{LinuxDo: profile})
	user.Extra = string(extra)
	user, err = repository.SaveUser(user)
	if err != nil {
		return model.AuthSession{}, redirect, err
	}
	session, err := newSession(user)
	return session, redirect, err
}

func ParseToken(tokenText string) (TokenClaims, error) {
	claims := TokenClaims{}
	token, err := jwt.ParseWithClaims(tokenText, &claims, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("登录状态无效")
		}
		return []byte(config.Cfg.JWTSecret), nil
	})
	if err != nil || !token.Valid {
		return TokenClaims{}, errors.New("登录状态无效")
	}
	return claims, nil
}

func CurrentAuthUser(tokenText string) (model.AuthUser, bool) {
	claims, err := ParseToken(tokenText)
	if err != nil {
		return model.AuthUser{}, false
	}
	user, ok, err := repository.GetUserByID(claims.UserID)
	if err != nil || !ok {
		return model.AuthUser{}, false
	}
	if user.Status == model.UserStatusBan {
		return model.AuthUser{}, false
	}
	return model.PublicUser(user), true
}

func ListUsers(q model.Query) (model.UserList, error) {
	users, total, err := repository.ListUsers(q)
	if err != nil {
		return model.UserList{}, err
	}
	for i := range users {
		users[i].Password = ""
		normalizeUserDefaults(&users[i])
	}
	return model.UserList{Items: users, Total: int(total)}, nil
}

func SaveUser(user model.User, password string) (model.User, error) {
	user.Username = strings.TrimSpace(user.Username)
	if strings.ContainsAny(user.Username, " \t\r\n") {
		return user, safeMessageError{message: "用户名不能包含空格"}
	}
	if user.Username == "" {
		return user, safeMessageError{message: "用户名不能为空"}
	}
	if user.Role == "" || user.Role == model.UserRoleGuest {
		user.Role = model.UserRoleUser
	}
	if user.Status == "" {
		user.Status = model.UserStatusActive
	}
	if saved, ok, err := repository.GetUserByUsername(user.Username); err != nil {
		return user, err
	} else if ok && saved.ID != user.ID {
		return user, safeMessageError{message: "用户名已存在"}
	}
	isCreate := user.ID == ""
	if isCreate {
		user.ID = newID("user")
		user.CreatedAt = now()
	} else if saved, ok, err := repository.GetUserByID(user.ID); err != nil {
		return user, err
	} else if ok {
		user.CreatedAt = saved.CreatedAt
		user.Password = saved.Password
		user.AvatarURL = saved.AvatarURL
		user.Credits = saved.Credits
		user.Extra = saved.Extra
		user.BillingStrategy = saved.BillingStrategy
		user.PreferredGroup = saved.PreferredGroup
		if strings.TrimSpace(user.Group) == "" {
			user.Group = saved.Group
		}
		if user.LinuxDoID == "" {
			user.LinuxDoID = saved.LinuxDoID
		}
		user.LastLoginAt = saved.LastLoginAt
	}
	if password != "" {
		hash, err := hashPassword(password)
		if err != nil {
			return user, err
		}
		user.Password = hash
	}
	if isCreate && user.Password == "" {
		return user, safeMessageError{message: "密码不能为空"}
	}
	user.UpdatedAt = now()
	user.Group = normalizeUserGroup(user.Group)
	if user.BillingStrategy == "" {
		user.BillingStrategy = model.DefaultBillingStrategy
	}
	if isCreate && user.PreferredGroup == "" {
		user.PreferredGroup = model.DefaultUserGroup
	}
	user, err := repository.SaveUser(user)
	user.Password = ""
	return user, err
}

func AdjustUserCredits(id string, credits float64) (model.User, error) {
	credits = normalizeCredits(credits)
	user, ok, err := repository.GetUserByID(id)
	if err != nil || !ok {
		if err != nil {
			return user, err
		}
		return user, safeMessageError{message: "用户不存在"}
	}
	oldCredits := user.Credits
	user.Credits = credits
	user.UpdatedAt = now()
	user, err = repository.SaveUser(user)
	if err == nil && oldCredits != credits {
		_, err = repository.SaveCreditLog(model.CreditLog{
			ID:        newID("credit"),
			UserID:    user.ID,
			Type:      model.CreditLogTypeAdminAdjust,
			Amount:    credits - oldCredits,
			Balance:   credits,
			Remark:    "后台手动调整",
			CreatedAt: now(),
		})
	}
	user.Password = ""
	return user, err
}

func ConsumeUserCredits(userID string, modelName string, credits float64, path string, task ...any) error {
	credits = normalizeBillingCredits(credits)
	var workflowTask any
	billing := ModelBillingSnapshot{}
	for _, value := range task {
		if snapshot, ok := value.(ModelBillingSnapshot); ok {
			billing = snapshot
		} else {
			workflowTask = value
		}
	}
	if credits <= 0 {
		if workflowTask != nil {
			return repository.InsertWorkflowTask(workflowTask)
		}
		return nil
	}
	sharedQuota, quotaErr := modelGroupSharedQuota(billing.Group)
	if quotaErr != nil {
		return quotaErr
	}
	quotaReserved := false
	if sharedQuota > 0 {
		ok, err := repository.AddModelGroupUsage(billing.Group, 1, sharedQuota)
		if err != nil {
			return err
		}
		if !ok {
			return safeMessageError{message: "福利生图次数已用完"}
		}
		quotaReserved = true
	}
	if billing.APIKeyID != "" {
		key, ok, err := repository.GetAPIKeyByID(billing.APIKeyID)
		if err != nil {
			return err
		}
		if ok && key.QuotaLimit > 0 && key.QuotaUsed+credits > key.QuotaLimit+0.000001 {
			if quotaReserved {
				_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
			}
			return safeMessageError{message: "API 密钥额度已用尽"}
		}
	}
	timestamp := now()
	// 按扣费策略决定：扣套餐周期、回落钱包，或（仅扣套餐时）拒绝调用。
	period, decision := resolvePackageCharge(userID, billing.Group, credits, userBillingStrategy(userID))
	if decision == packageReject {
		if quotaReserved {
			_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
		}
		if billing.Group != model.PackageGroup {
			return safeMessageError{message: "当前为「仅扣套餐」，该调用分组不在套餐范围内"}
		}
		return safeMessageError{message: "套餐额度不足，当前为「仅扣套餐」"}
	}
	if decision == packageUse {
		charged, chargeErr := repository.ConsumePackagePeriod(period.ID, credits, timestamp)
		if chargeErr == nil && charged {
			billing.PackagePeriodID = period.ID
			extra, _ := json.Marshal(map[string]any{"model": modelName, "path": path, "group": billing.Group, "groupRatio": billing.GroupRatio, "apiKeyId": billing.APIKeyID, "packagePeriodId": period.ID})
			_, logErr := repository.SaveCreditLog(model.CreditLog{
				ID:        newID("credit"),
				UserID:    userID,
				Type:      model.CreditLogTypePackageConsume,
				Amount:    -credits,
				Remark:    "套餐调用 " + modelName,
				Extra:     string(extra),
				CreatedAt: timestamp,
			})
			usageID := newID("pkgu")
			usageErr := repository.InsertPackageUsage(model.UserPackageUsage{
				ID:        usageID,
				UserID:    userID,
				PeriodID:  period.ID,
				Model:     modelName,
				Path:      path,
				Group:     billing.Group,
				Credits:   credits,
				CreatedAt: timestamp,
			})
			if logErr == nil && usageErr == nil {
				if workflowTask != nil {
					if err := repository.InsertWorkflowTask(workflowTask); err != nil {
						_ = repository.RefundPackagePeriod(period.ID, credits)
						_ = repository.MarkPackageUsageRefunded(usageID)
						if quotaReserved {
							_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
						}
						return err
					}
				}
				if billing.APIKeyID != "" {
					_ = repository.AddAPIKeyQuotaUsage(billing.APIKeyID, credits)
				}
				return nil
			}
			_ = repository.RefundPackagePeriod(period.ID, credits)
		}
		// 周期扣费未成功（例如并发抢占）：仅扣套餐时必须拒绝，不能悄悄改扣钱包。
		if userBillingStrategy(userID) == "subscription_only" {
			if quotaReserved {
				_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
			}
			return safeMessageError{message: "套餐额度不足，当前为「仅扣套餐」"}
		}
	}
	extra, _ := json.Marshal(map[string]any{"model": modelName, "path": path, "group": billing.Group, "groupRatio": billing.GroupRatio, "apiKeyId": billing.APIKeyID})
	_, ok, err := repository.ConsumeUserCredits(userID, credits, timestamp, model.CreditLog{
		ID:        newID("credit"),
		UserID:    userID,
		Type:      model.CreditLogTypeAIConsume,
		Amount:    -credits,
		Remark:    "调用模型 " + modelName,
		Extra:     string(extra),
		CreatedAt: timestamp,
	}, workflowTask)
	if err != nil {
		if quotaReserved {
			_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
		}
		return err
	}
	if !ok {
		if quotaReserved {
			_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
		}
		return safeMessageError{message: "算力点不足"}
	}
	if billing.APIKeyID != "" {
		_ = repository.AddAPIKeyQuotaUsage(billing.APIKeyID, credits)
	}
	return nil
}

func RefundUserCredits(userID string, modelName string, credits float64, path string, snapshots ...ModelBillingSnapshot) error {
	billing := ModelBillingSnapshot{}
	if len(snapshots) > 0 {
		billing = snapshots[0]
	}
	credits = normalizeBillingCredits(credits)
	if credits <= 0 {
		return nil
	}
	// 套餐扣费只还回套餐周期，绝不能退进钱包（否则套餐额度会变成钱包余额）。
	if usage, found, usageErr := repository.LatestUnrefundedPackageUsage(userID, modelName, credits); usageErr == nil && found {
		if err := repository.RefundPackagePeriod(usage.PeriodID, usage.Credits); err != nil {
			return err
		}
		_ = repository.MarkPackageUsageRefunded(usage.ID)
		if billing.APIKeyID != "" {
			_ = repository.AddAPIKeyQuotaUsage(billing.APIKeyID, -usage.Credits)
		}
		if sharedQuota, _ := modelGroupSharedQuota(billing.Group); sharedQuota > 0 {
			_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
		}
		extra, _ := json.Marshal(map[string]any{"model": modelName, "path": path, "group": billing.Group, "packagePeriodId": usage.PeriodID})
		_, err := repository.SaveCreditLog(model.CreditLog{
			ID:        newID("credit"),
			UserID:    userID,
			Type:      model.CreditLogTypeAIRefund,
			Amount:    usage.Credits,
			Remark:    "套餐调用失败返还 " + modelName,
			Extra:     string(extra),
			CreatedAt: now(),
		})
		return err
	}
	user, ok, err := repository.RefundUserCredits(userID, credits, now())
	if err != nil {
		return err
	}
	if !ok {
		return safeMessageError{message: "用户不存在"}
	}
	if billing.APIKeyID != "" {
		_ = repository.AddAPIKeyQuotaUsage(billing.APIKeyID, -credits)
	}
	if sharedQuota, _ := modelGroupSharedQuota(billing.Group); sharedQuota > 0 {
		_, _ = repository.AddModelGroupUsage(billing.Group, -1, sharedQuota)
	}
	extra, _ := json.Marshal(map[string]any{"model": modelName, "path": path, "group": billing.Group, "groupRatio": billing.GroupRatio, "apiKeyId": billing.APIKeyID})
	_, err = repository.SaveCreditLog(model.CreditLog{
		ID:        newID("credit"),
		UserID:    userID,
		Type:      model.CreditLogTypeAIRefund,
		Amount:    credits,
		Balance:   user.Credits,
		Remark:    "模型调用失败返还 " + modelName,
		Extra:     string(extra),
		CreatedAt: now(),
	})
	return err
}

func ListCreditLogs(q model.Query) (model.CreditLogList, error) {
	logs, total, err := repository.ListCreditLogs(q)
	if err != nil {
		return model.CreditLogList{}, err
	}
	return model.CreditLogList{Items: logs, Total: int(total)}, nil
}

func SaveCreditLog(log model.CreditLog) (model.CreditLog, error) {
	log.Amount = normalizeCredits(log.Amount)
	log.Balance = normalizeCredits(log.Balance)
	if log.ID == "" {
		log.ID = newID("credit")
		log.CreatedAt = now()
	}
	return repository.SaveCreditLog(log)
}

func DeleteCreditLog(id string) error {
	return repository.DeleteCreditLog(id)
}

func DeleteUser(id string) error {
	return repository.DeleteUser(id)
}

// GetUserDetail 返回后台用户详情及用量摘要（不返回密码）。
func GetUserDetail(id string) (model.UserDetail, error) {
	user, ok, err := repository.GetUserByID(id)
	if err != nil {
		return model.UserDetail{}, err
	}
	if !ok {
		return model.UserDetail{}, safeMessageError{message: "用户不存在"}
	}
	user.Password = ""
	normalizeUserDefaults(&user)
	summary, err := repository.UserCreditLogSummary(id)
	if err != nil {
		return model.UserDetail{}, err
	}
	keys, err := repository.ListUserAPIKeys(id)
	if err != nil {
		return model.UserDetail{}, err
	}
	active := 0
	for _, key := range keys {
		if key.Active {
			active++
		}
	}
	packages, err := ListUserPackages(id)
	if err != nil {
		return model.UserDetail{}, err
	}
	return model.UserDetail{User: user, Summary: summary, APIKeyCount: len(keys), ActiveAPIKeyCount: active, Packages: packages}, nil
}

// SetUserStatus 快速启用或禁用用户（对齐 New API 的 enable/disable 动作）。
func SetUserStatus(id string, status model.UserStatus) (model.User, error) {
	if status != model.UserStatusActive && status != model.UserStatusBan {
		return model.User{}, safeMessageError{message: "状态无效"}
	}
	user, ok, err := repository.GetUserByID(id)
	if err != nil {
		return user, err
	}
	if !ok {
		return user, safeMessageError{message: "用户不存在"}
	}
	user.Status = status
	user.UpdatedAt = now()
	user, err = repository.SaveUser(user)
	user.Password = ""
	return user, err
}

func GuestUser() model.AuthUser {
	return model.AuthUser{ID: "", Username: "guest", Role: model.UserRoleGuest}
}

func newSession(user model.User) (model.AuthSession, error) {
	token, err := newToken(user)
	if err != nil {
		return model.AuthSession{}, err
	}
	return model.AuthSession{Token: token, User: model.PublicUser(user)}, nil
}

func newToken(user model.User) (string, error) {
	expireHours := config.Cfg.JWTExpireHours
	if expireHours <= 0 {
		expireHours = 168
	}
	claims := TokenClaims{
		UserID:   user.ID,
		Username: user.Username,
		Role:     user.Role,
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(time.Duration(expireHours) * time.Hour)),
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			Subject:   user.ID,
		},
	}
	return jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(config.Cfg.JWTSecret))
}

func hashPassword(password string) (string, error) {
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	return string(hash), err
}

func now() string {
	return time.Now().Format(time.RFC3339)
}

func newID(prefix string) string {
	return prefix + "-" + uuid.NewString()
}

func normalizeUserGroup(group string) string {
	group = strings.TrimSpace(group)
	if group == "" {
		return model.DefaultUserGroup
	}
	return group
}

func normalizeUserDefaults(user *model.User) {
	if user.Status == "" {
		user.Status = model.UserStatusActive
	}
	user.Group = normalizeUserGroup(user.Group)
}

type linuxDoTokenResponse struct {
	AccessToken string `json:"access_token"`
}

type linuxDoUserResponse struct {
	ID             int64  `json:"id"`
	Username       string `json:"username"`
	Name           string `json:"name"`
	AvatarTemplate string `json:"avatar_template"`
}

func linuxDoAccessToken(r *http.Request, code string, setting model.PrivateLinuxDoAuthSetting) (string, error) {
	values := url.Values{}
	values.Set("client_id", setting.ClientID)
	values.Set("client_secret", setting.ClientSecret)
	values.Set("grant_type", "authorization_code")
	values.Set("code", code)
	values.Set("redirect_uri", linuxDoRedirectURI(r))
	req, _ := http.NewRequest(http.MethodPost, config.Cfg.LinuxDoTokenURL, strings.NewReader(values.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var payload linuxDoTokenResponse
	if err := doLinuxDoJSON(req, &payload); err != nil {
		return "", err
	}
	if strings.TrimSpace(payload.AccessToken) == "" {
		return "", safeMessageError{message: "Linux.do 登录失败"}
	}
	return payload.AccessToken, nil
}

func linuxDoRedirectURI(r *http.Request) string {
	return RequestOrigin(r) + "/api/auth/linux-do/callback"
}

func linuxDoProfile(token string) (linuxDoUserResponse, error) {
	req, _ := http.NewRequest(http.MethodGet, config.Cfg.LinuxDoUserInfoURL, nil)
	req.Header.Set("Authorization", "Bearer "+token)
	var payload linuxDoUserResponse
	err := doLinuxDoJSON(req, &payload)
	return payload, err
}

func doLinuxDoJSON(req *http.Request, payload any) error {
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return safeMessageError{message: "Linux.do 登录失败"}
	}
	return json.NewDecoder(bytes.NewReader(body)).Decode(payload)
}

func linuxDoUsername(username string, id string) string {
	base := strings.TrimSpace(username)
	if base == "" {
		base = "linuxdo-" + id
	}
	if _, ok, err := repository.GetUserByUsername(base); err != nil || !ok {
		return base
	}
	return base + "-" + id
}

func linuxDoAvatar(template string) string {
	if strings.TrimSpace(template) == "" {
		return ""
	}
	if strings.HasPrefix(template, "//") {
		template = "https:" + template
	}
	if strings.HasPrefix(template, "/") {
		template = "https://linux.do" + template
	}
	return strings.ReplaceAll(template, "{size}", "120")
}

func decodeState(state string) string {
	data, err := base64.RawURLEncoding.DecodeString(state)
	if err != nil {
		return "/"
	}
	return safeRedirectPath(string(data))
}

// safeRedirectPath 仅放行站内相对路径，拦截开放重定向。浏览器会忽略 URL 中的
// Tab/换行/回车，并把 //host 或 /\host 解析为协议相对的跨站地址，因此先剥离这些
// 控制字符，再拒绝 // 与 /\ 前缀。
func safeRedirectPath(redirect string) string {
	cleaned := strings.Map(func(r rune) rune {
		if r == '\t' || r == '\n' || r == '\r' {
			return -1
		}
		return r
	}, redirect)
	if !strings.HasPrefix(cleaned, "/") || strings.HasPrefix(cleaned, "//") || strings.HasPrefix(cleaned, "/\\") {
		return "/"
	}
	return cleaned
}

func RequestOrigin(r *http.Request) string {
	host := strings.TrimSpace(r.Header.Get("X-Forwarded-Host"))
	if host == "" {
		host = r.Host
	}
	proto := strings.TrimSpace(r.Header.Get("X-Forwarded-Proto"))
	if proto == "" {
		proto = "http"
	}
	return proto + "://" + host
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func WarnDefaultSecurityConfig() {
	if config.Cfg.AdminUsername == "admin" && config.Cfg.AdminPassword == "infinite-canvas" {
		log.Println("WARNING: using default admin credentials, please set ADMIN_USERNAME and ADMIN_PASSWORD to safer values before deployment")
	}
}
