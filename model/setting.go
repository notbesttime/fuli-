package model

import "encoding/json"

type SettingKey string

const (
	SettingKeyPublic                 SettingKey = "public"
	SettingKeyPrivate                SettingKey = "private"
	SettingKeyAgentSkillsInitialized SettingKey = "agent-skills-initialized"

	StorageProviderTypeS3     = "s3"
	StorageProviderTypeWebDAV = "webdav"
)

// ModelChannel 模型渠道配置。
type ModelChannel struct {
	ID       string   `json:"id"`
	Protocol string   `json:"protocol"`
	Name     string   `json:"name"`
	BaseURL  string   `json:"baseUrl"`
	APIKey   string   `json:"apiKey"`
	// APIKeyAppend / APIKeyRemove 仅用于后台编辑时的增量修改：追加新 Key、按从 0 开始的序号删除旧 Key，不落库。
	APIKeyAppend string   `json:"apiKeyAppend,omitempty"`
	APIKeyRemove []int    `json:"apiKeyRemove,omitempty"`
	Models       []string `json:"models"`
	Groups   []string `json:"groups,omitempty"`
	Weight   int      `json:"weight"`
	Timeout  int      `json:"timeout"`
	Enabled  bool     `json:"enabled"`
	Remark   string   `json:"remark"`
	// DisableStreamUsage 某些上游不接受 stream_options.include_usage，开启后流式请求不补该字段。
	DisableStreamUsage bool            `json:"disableStreamUsage,omitempty"`
	UploadAPIKey       string          `json:"uploadApiKey,omitempty"`
	BridgeID           string          `json:"bridgeId,omitempty"`
	ComfyURL           string          `json:"comfyUrl,omitempty"`
	WorkflowDir        string          `json:"workflowDir,omitempty"`
	Workflows          []WorkflowEntry `json:"workflows,omitempty"`

	ModelCapabilities map[string]string `json:"modelCapabilities,omitempty"`
	// ModelMapping 模型重定向：对外模型名 -> 上游真实模型名
	ModelMapping         map[string]string `json:"modelMapping,omitempty"`
	ParameterTranslation string            `json:"parameterTranslation,omitempty"`
}

type WorkflowFieldMapping struct {
	ID                 string `json:"id,omitempty"`
	NodeID             string `json:"nodeId"`
	ClassType          string `json:"classType,omitempty"`
	FieldName          string `json:"fieldName"`
	FieldType          string `json:"fieldType,omitempty"`
	Label              string `json:"label,omitempty"`
	Role               string `json:"role,omitempty"`
	SafeToOverride     *bool  `json:"safeToOverride,omitempty"`
	OptionsSource      string `json:"optionsSource,omitempty"`
	Source             string `json:"source,omitempty"`
	SourceIndex        int    `json:"sourceIndex,omitempty"`
	ImageOrder         int    `json:"imageOrder,omitempty"`
	FieldValue         any    `json:"fieldValue,omitempty"`
	Value              any    `json:"value,omitempty"`
	Default            any    `json:"default,omitempty"`
	DefaultValue       any    `json:"defaultValue,omitempty"`
	Enabled            *bool  `json:"enabled,omitempty"`
	Required           bool   `json:"required,omitempty"`
	RandomEnabled      bool   `json:"randomEnabled,omitempty"`
	BindPrompt         bool   `json:"bindPrompt,omitempty"`
	SourceFromUpstream bool   `json:"sourceFromUpstream,omitempty"`
	SourceAutomatic    *bool  `json:"sourceAutomatic,omitempty"`
	Options            []any  `json:"options,omitempty"`
	Min                any    `json:"min,omitempty"`
	Max                any    `json:"max,omitempty"`
	Step               any    `json:"step,omitempty"`
}

type WorkflowEntry struct {
	Provider      string                 `json:"provider"`
	Kind          string                 `json:"kind"`
	WorkflowID    string                 `json:"workflowId"`
	Title         string                 `json:"title"`
	Capability    string                 `json:"capability"`
	Enabled       bool                   `json:"enabled"`
	Fields        []WorkflowFieldMapping `json:"fields"`
	WorkflowJSON  map[string]any         `json:"workflowJson,omitempty"`
	WorkflowGraph map[string]any         `json:"workflowGraph,omitempty"`
}

type WorkflowSummary struct {
	Provider   string `json:"provider"`
	Kind       string `json:"kind"`
	WorkflowID string `json:"workflowId"`
	Title      string `json:"title"`
	Capability string `json:"capability"`
	Enabled    bool   `json:"enabled"`
}

// 模型计费方式。
const (
	BillingModeImage   = "image"   // 按张
	BillingModeSecond  = "second"  // 按秒
	BillingModeRequest = "request" // 按次
	BillingModeToken   = "token"   // 按 token（元/百万 tokens）
)

// ModelPriceTier 动态计费档位：按输入 token 长度命中不同价格档（单位均为元 / 百万 tokens）。
type ModelPriceTier struct {
	Key             string  `json:"key"`                      // 档位标识，如 0_272k / tier_2
	Description     string  `json:"description,omitempty"`    // 说明，如「完整输入长度 ≤ 272K」
	MaxInputTokens  int     `json:"maxInputTokens,omitempty"` // 该档位覆盖的最大输入 token；0 表示不限制（最后一档）
	InputPrice      float64 `json:"inputPrice,omitempty"`
	OutputPrice     float64 `json:"outputPrice,omitempty"`
	CachePrice      float64 `json:"cachePrice,omitempty"`
	CacheWritePrice float64 `json:"cacheWritePrice,omitempty"`
}

// ModelPriceSet 一组 token 单价，单位「元 / 百万 tokens」。字段为 0 表示不覆盖、沿用基础价。
type ModelPriceSet struct {
	Input      float64 `json:"input,omitempty"`
	Output     float64 `json:"output,omitempty"`
	Cache      float64 `json:"cache,omitempty"`
	CacheWrite float64 `json:"cacheWrite,omitempty"`
}

// ModelPriceWindow 时段窗口，Start / End 为 "HH:MM"，左闭右开。
type ModelPriceWindow struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

// ModelTimePricing 时段定价（例如 DeepSeek 的高峰 / 空闲价）。
// 命中 PeakWindows 且星期匹配时按 Peak 计费，其余时间按 OffPeak 计费；
// 某一字段为 0 时沿用基础价（或动态档位价），便于只覆盖需要变化的部分。
type ModelTimePricing struct {
	Enabled bool `json:"enabled"`
	// Timezone IANA 时区名，留空默认 Asia/Shanghai。
	Timezone string `json:"timezone,omitempty"`
	// Weekdays 高峰价生效的星期，1=周一 … 7=周日；留空表示每天都生效。
	Weekdays []int `json:"weekdays,omitempty"`
	// PeakWindows 高峰时段窗口；留空表示没有高峰时段（全天按空闲价）。
	PeakWindows []ModelPriceWindow `json:"peakWindows,omitempty"`
	Peak        ModelPriceSet      `json:"peak"`
	OffPeak     ModelPriceSet      `json:"offPeak"`
}

// ModelCost 模型计费配置。Price 的单位由 BillingMode 决定，均为人民币参考价。
type ModelCost struct {
	Model       string  `json:"model"`
	Resolution  string  `json:"resolution,omitempty"`
	BillingMode string  `json:"billingMode,omitempty"`
	Price       float64 `json:"price,omitempty"`
	Credits     float64 `json:"credits"`
	// token 计费：单位均为「元 / 百万 tokens」。
	// CachePrice 为缓存读取（命中）价，CacheWritePrice 为缓存写入（未命中）价。
	InputPrice      float64 `json:"inputPrice,omitempty"`
	OutputPrice     float64 `json:"outputPrice,omitempty"`
	CachePrice      float64 `json:"cachePrice,omitempty"`
	CacheWritePrice float64 `json:"cacheWritePrice,omitempty"`
	// 官方显示价（仅展示参考，不参与扣费）；留空则展示标准价。
	OfficialInputPrice      float64 `json:"officialInputPrice,omitempty"`
	OfficialOutputPrice     float64 `json:"officialOutputPrice,omitempty"`
	OfficialCachePrice      float64 `json:"officialCachePrice,omitempty"`
	OfficialCacheWritePrice float64 `json:"officialCacheWritePrice,omitempty"`
	// Tiers 动态分档定价；为空时按上面的基础价计费。
	Tiers []ModelPriceTier `json:"tiers,omitempty"`
	// TimePricing 时段定价；为 nil 或未启用时按基础价 / 档位价计费。时段价优先于档位价。
	TimePricing *ModelTimePricing `json:"timePricing,omitempty"`
	Vendor      string            `json:"vendor,omitempty"`
	Tags   []string         `json:"tags,omitempty"`
	// Desc 模型简介，用于模型广场卡片预览与详情弹窗。
	Desc string `json:"desc,omitempty"`
	// ReleaseDate 发布时间（YYYY-MM-DD），模型广场默认按它从新到旧排序。
	ReleaseDate string `json:"releaseDate,omitempty"`
	// Order 手动排序值，越小越靠前；为 0 时按发布时间排序。
	Order int `json:"order,omitempty"`
}

// ModelGroup 模型分组，ratio 为该分组的价格倍率。
type ModelGroup struct {
	ID    string  `json:"id"`
	Name  string  `json:"name"`
	Ratio float64 `json:"ratio"`
	Desc  string  `json:"desc,omitempty"`
	// 福利分组：固定单次算力点、累计消费解锁门槛、全平台共享次数与允许模型。
	FixedCredits float64  `json:"fixedCredits,omitempty"`
	UnlockSpend  float64  `json:"unlockSpend,omitempty"`
	SharedQuota  int64    `json:"sharedQuota,omitempty"`
	SharedUsed   int64    `json:"sharedUsed,omitempty"`
	Models       []string `json:"models,omitempty"`
}

// PricingSetting 计费与分组配置。
type PricingSetting struct {
	Currency   string       `json:"currency"`
	CreditRate float64      `json:"creditRate"` // 每算力点对应的人民币金额（元/点）。
	Groups     []ModelGroup `json:"groups"`
}

// PublicModelChannelSetting 公开模型渠道配置。
type PublicModelChannelSetting struct {
	AvailableModels        []string                 `json:"availableModels"`
	AvailableWorkflows     []string                 `json:"availableWorkflows"`
	ModelCosts             []ModelCost              `json:"modelCosts"`
	Pricing                PricingSetting           `json:"pricing"`
	Channels               []PublicModelChannelInfo `json:"channels"`
	DefaultModel           string                   `json:"defaultModel"`
	DefaultImageModel      string                   `json:"defaultImageModel"`
	DefaultVideoModel      string                   `json:"defaultVideoModel"`
	DefaultTextModel       string                   `json:"defaultTextModel"`
	SystemPrompt           string                   `json:"systemPrompt"`
	SystemPrompts          SystemPromptSetting      `json:"systemPrompts"`
	AllowCustomChannel     *bool                    `json:"allowCustomChannel"`
	AllowUserRemoteChannel *bool                    `json:"allowUserRemoteChannel"`
}

type SystemPromptSetting struct {
	Image         string `json:"image"`
	Video         string `json:"video"`
	Text          string `json:"text"`
	Workflow      string `json:"workflow"`
	WorkflowAgent string `json:"workflowAgent"`
}

type PublicModelChannelInfo struct {
	ParameterTranslationModels []string          `json:"parameterTranslationModels,omitempty"`
	ID                         string            `json:"id"`
	Protocol                   string            `json:"protocol"`
	Name                       string            `json:"name"`
	BaseURL                    string            `json:"baseUrl"`
	Models                     []string          `json:"models"`
	Groups                     []string          `json:"groups,omitempty"`
	Weight                     int               `json:"weight"`
	Timeout                    int               `json:"timeout"`
	Enabled                    bool              `json:"enabled"`
	Remark                     string            `json:"remark"`
	Workflows                  []WorkflowSummary `json:"workflows,omitempty"`

	ModelCapabilities map[string]string `json:"modelCapabilities,omitempty"`
}

// PublicSetting 公开配置。
type Announcement struct {
	ID          string `json:"id"`
	Title       string `json:"title"`
	Content     string `json:"content"`
	Type        string `json:"type"`
	PublishDate string `json:"publishDate"`
	Enabled     bool   `json:"enabled"`
	Pinned      bool   `json:"pinned"`
}

type PublicSetting struct {
	Announcements []Announcement            `json:"announcements"`
	Recharge      RechargeSetting           `json:"recharge"`
	ModelChannel  PublicModelChannelSetting `json:"modelChannel"`
	Auth          PublicAuthSetting         `json:"auth"`
	Storage       PublicStorageSetting      `json:"storage"`
	Legal         LegalSetting              `json:"legal"`
}

// LegalSetting 站点协议与说明文档，由后台维护并对外公开读取。
type LegalSetting struct {
	Terms   LegalDocument `json:"terms"`
	Privacy LegalDocument `json:"privacy"`
	About   LegalDocument `json:"about"`
}

// LegalDocument 单份协议或说明文档。
type LegalDocument struct {
	Title     string `json:"title"`
	Content   string `json:"content"`
	Enabled   bool   `json:"enabled"`
	UpdatedAt string `json:"updatedAt,omitempty"`
}

// RechargeSetting 外部购码入口；不表示外部订单或支付状态已同步。
type RechargeSetting struct {
	Enabled     *bool          `json:"enabled"`
	StoreURL    string         `json:"storeUrl"`
	Notice      string         `json:"notice"`
	Contact     string         `json:"contact"`
	LargeAmount float64        `json:"largeAmount"`
	Tiers       []RechargeTier `json:"tiers"`
}

type RechargeTier struct {
	Amount float64 `json:"amount"`
	URL    string  `json:"url"`
}

type PublicStorageSetting struct {
	Mode                    string `json:"mode"`
	AllowUserProvider       bool   `json:"allowUserProvider"`
	AllowUserGlobalProvider bool   `json:"allowUserGlobalProvider"`
}

type PublicStorageConfig struct {
	PublicStorageSetting
	AutoSyncAllAssets bool `json:"autoSyncAllAssets"`
}

type PublicAuthSetting struct {
	AllowRegister     *bool                    `json:"allowRegister"`
	EmailVerification bool                     `json:"emailVerification"`
	LinuxDo           PublicLinuxDoAuthSetting `json:"linuxDo"`
}

type PublicLinuxDoAuthSetting struct {
	Enabled bool `json:"enabled"`
}

// PrivateSetting 私有配置。
type PrivateSetting struct {
	Channels      []ModelChannel        `json:"channels"`
	PromptSync    PromptSyncSetting     `json:"promptSync"`
	AILog         AILogSetting          `json:"aiLog"`
	Auth          PrivateAuthSetting    `json:"auth"`
	Storage       PrivateStorageSetting `json:"storage"`
	ChannelHealth ChannelHealthSetting  `json:"channelHealth"`
}

// ChannelHealthSetting 渠道换号重试与熔断配置。
type ChannelHealthSetting struct {
	RetryTimes              int  `json:"retryTimes"`              // 换号重试次数，0 表示关闭
	DeadCooldownMinutes     int  `json:"deadCooldownMinutes"`     // 密钥失效/封禁/额度耗尽冷却分钟数
	RateLimitCooldownSec    int  `json:"rateLimitCooldownSec"`    // 限流冷却秒数
	UpstreamFailureLimit    int  `json:"upstreamFailureLimit"`    // 上游波动连续失败熔断阈值
	UpstreamCooldownMinutes int  `json:"upstreamCooldownMinutes"` // 上游波动冷却分钟数
	TimeoutRetry            bool `json:"timeoutRetry"`            // 网络错误/5xx 是否换号重试
}

type AILogSetting struct {
	LocalDirectReportEnabled *bool               `json:"localDirectReportEnabled"`
	Cleanup                  AILogCleanupSetting `json:"cleanup"`
}

type AILogCleanupSetting struct {
	Enabled       *bool  `json:"enabled"`
	RetentionDays int    `json:"retentionDays"`
	Cron          string `json:"cron"`
}

type PrivateStorageSetting struct {
	Mode                    string                      `json:"mode"`
	AllowUserProvider       bool                        `json:"allowUserProvider"`
	AllowUserGlobalProvider bool                        `json:"allowUserGlobalProvider"`
	AutoSyncAllAssets       bool                        `json:"autoSyncAllAssets"`
	Providers               []StorageProvider           `json:"providers"`
	RoundRobinCursor        int                         `json:"roundRobinCursor"`
	CapacityCheck           StorageCapacityCheckSetting `json:"capacityCheck"`
	CapacityLimitBytes      int64                       `json:"capacityLimitBytes"`
}

type StorageProvider struct {
	ID                  string `json:"id"`
	Name                string `json:"name"`
	Type                string `json:"type"`
	Endpoint            string `json:"endpoint"`
	AllowPrivateNetwork bool   `json:"allowPrivateNetwork,omitempty"`
	Region              string `json:"region"`
	Bucket              string `json:"bucket"`
	BucketInHost        bool   `json:"bucketInHost,omitempty"`
	AccessKeyID         string `json:"accessKeyId"`
	SecretAccessKey     string `json:"secretAccessKey"`
	PublicBaseURL       string `json:"publicBaseUrl"`
	PathPrefix          string `json:"pathPrefix"`
	Username            string `json:"username"`
	Password            string `json:"password"`
	Weight              int    `json:"weight"`
	Enabled             bool   `json:"enabled"`
	OwnerUserID         string `json:"ownerUserId"`
	CapacityBytes       int64  `json:"capacityBytes"`
	CapacityCheckedAt   string `json:"capacityCheckedAt"`
	CapacityExceeded    bool   `json:"capacityExceeded"`
}

type StorageCapacityCheckSetting struct {
	Enabled *bool  `json:"enabled"`
	Cron    string `json:"cron"`
}

// PromptSyncSetting 提示词定时同步配置。
type PromptSyncSetting struct {
	Enabled *bool  `json:"enabled"`
	Cron    string `json:"cron"`
}

type PrivateAuthSetting struct {
	LinuxDo PrivateLinuxDoAuthSetting `json:"linuxDo"`
}

type PrivateLinuxDoAuthSetting struct {
	ClientID     string `json:"clientId"`
	ClientSecret string `json:"clientSecret"`
}

// Setting 系统配置。
type Setting struct {
	Key       SettingKey      `json:"key" gorm:"primaryKey"`
	Value     json.RawMessage `json:"value" gorm:"serializer:json"`
	CreatedAt string          `json:"createdAt" gorm:"size:64"`
	UpdatedAt string          `json:"updatedAt" gorm:"size:64"`
}

// Settings 系统公开和私有配置。
type Settings struct {
	Public  PublicSetting  `json:"public"`
	Private PrivateSetting `json:"private"`
}
