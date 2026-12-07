package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/service"
)

const userModelChannelHeader = "X-User-Model-Channel-ID"

func selectAIRequestChannel(r *http.Request, user model.AuthUser, modelName string, channelID string, userChannelID string, publicOnly bool, requestedGroup ...string) (model.ModelChannel, string, error) {
	channel, resolvedUserChannelID, _, err := selectAIRequestChannelWithGroup(r, user, modelName, channelID, userChannelID, publicOnly, requestedGroup...)
	return channel, resolvedUserChannelID, err
}

// selectAIRequestChannelWithGroup 选渠道并返回实际命中的调用组，供分组兜底与计费使用。
func selectAIRequestChannelWithGroup(r *http.Request, user model.AuthUser, modelName string, channelID string, userChannelID string, publicOnly bool, requestedGroup ...string) (model.ModelChannel, string, string, error) {
	userChannelID = strings.TrimSpace(userChannelID)
	if userChannelID != "" {
		channel, err := service.SelectUserLocalModelChannelForModel(user.ID, modelName, userChannelID)
		return channel, userChannelID, "", err
	}
	if !service.UserCanUseRemoteModelChannel(user) {
		return model.ModelChannel{}, "", "", fmt.Errorf("当前账号未开放云端渠道")
	}
	if !service.APIKeyAllowsModel(user, modelName) {
		return model.ModelChannel{}, "", "", fmt.Errorf("API 密钥不允许使用该模型")
	}
	groups := requestedGroup
	if user.APIKey != nil && user.APIKey.SmartRoute && len(groups) == 0 {
		groups = []string{service.ResolveSmartGroupForModel(modelName)}
	}
	if len(groups) == 0 {
		groups = []string{service.ResolveModelGroupForModel(user, modelName, "")}
	} else {
		groups[0] = service.ResolveModelGroupForModel(user, modelName, groups[0])
	}
	ctx, err := service.WithModelGroupSnapshot(r.Context(), user, groups...)
	if err != nil {
		return model.ModelChannel{}, "", "", err
	}
	*r = *r.WithContext(ctx)
	channel, err := service.SelectModelChannelInContext(ctx, modelName, service.ResolvePublicChannelID(channelID), publicOnly)
	return channel, "", service.RequestBillingSnapshot(ctx).Group, err
}

func failAIChannelSelect(w http.ResponseWriter, err error, fallback string) {
	if _, ok := err.(interface{ SafeMessage() string }); ok {
		FailError(w, err)
		return
	}
	message := strings.TrimSpace(err.Error())
	if message == "API 密钥不允许使用该模型" {
		FailWithStatus(w, http.StatusForbidden, message)
		return
	}
	switch message {
	case "当前账号未开放云端渠道", "请先登录", "缺少模型名称", "缺少模型渠道", "本地渠道不存在", "本地渠道配置不完整", "本地渠道不支持该模型", "指定模型渠道不可用", "模型未开放", "API 密钥不允许使用该模型":
		Fail(w, message)
	default:
		Fail(w, fallback)
	}
}

func AIImagesGenerations(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/images/generations")
}

func AIImagesEdits(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/images/edits")
}

func AIChatCompletions(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/chat/completions")
}

func AIResponses(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/responses")
}

func AIVideos(w http.ResponseWriter, r *http.Request) {
	proxyAIVideoTaskRequest(w, r)
}

func AIVideo(w http.ResponseWriter, r *http.Request, id string) {
	if serveAIVideoTask(w, r, id) {
		return
	}
	if isClientVideoTaskID(id) {
		OK(w, map[string]any{"id": id, "task_id": id, "object": "video", "status": "queued", "progress": 0})
		return
	}
	proxyAIGetRequest(w, r, "/videos/"+id)
}

func AIVideoContent(w http.ResponseWriter, r *http.Request, id string) {
	for _, adapter := range builtinAIProtocols {
		if adapter.videoContent != nil && adapter.videoContent(w, r, id) {
			return
		}
	}
	proxyAIGetRequest(w, r, "/videos/"+id+"/content")
}

func AIAudioSpeech(w http.ResponseWriter, r *http.Request) {
	proxyAIRequest(w, r, "/audio/speech")
}

func AITTSVoices(w http.ResponseWriter, r *http.Request) {
	modelName := strings.TrimSpace(r.URL.Query().Get("model"))
	if modelName == "" {
		Fail(w, "缺少模型名称")
		return
	}
	proxyAIGetRequest(w, r, "/tts/voices?model="+url.QueryEscape(modelName))
}

func proxyAIGetRequest(w http.ResponseWriter, r *http.Request, path string) {
	startedAt := time.Now()
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	modelName := r.URL.Query().Get("model")
	if strings.TrimSpace(modelName) == "" {
		modelName = "Agnes-Video-V2.0"
	}
	channel, _, err := selectAIRequestChannel(r, user, modelName, r.Header.Get("X-Model-Channel-ID"), r.Header.Get(userModelChannelHeader), false)
	if err != nil {
		log.Printf("AI proxy select channel failed: model=%s err=%v", modelName, err)
		failAIChannelSelect(w, err, "AI 接口请求失败")
		return
	}
	upstreamPath := resolveAIProxyPath(channel, modelName, path)
	method := http.MethodGet
	var request *http.Request
	if service.IsMiniMaxChannel(channel) && service.IsMiniMaxTTSModelName(modelName) && strings.HasPrefix(path, "/tts/voices") {
		method = http.MethodPost
		upstreamPath = "/v1/get_voice"
		request, err = http.NewRequest(method, resolveAIProxyURL(channel, modelName, upstreamPath), strings.NewReader(`{"voice_type":"system"}`))
	} else {
		request, err = http.NewRequest(method, resolveAIProxyURL(channel, modelName, upstreamPath), nil)
	}
	if err != nil {
		Fail(w, "AI 接口请求失败")
		return
	}
	service.SetModelChannelAuthHeader(request, channel)
	if method == http.MethodPost {
		request.Header.Set("Content-Type", "application/json")
	}
	copyAIResponse(w, request, channel, aiLogContext{StartedAt: startedAt, Endpoint: path, Method: method, Model: modelName, Channel: channel, UserID: user.ID, UserDisplayName: firstNonEmpty(user.DisplayName, user.Username), RequestBody: summarizeQueryParams(r.URL.Query())}, nil)
}

func proxyAIRequest(w http.ResponseWriter, r *http.Request, path string) {
	startedAt := time.Now()
	body, contentType, modelName, err := readAIRequest(r)
	if err != nil {
		log.Printf("AI proxy request read failed: %v", err)
		Fail(w, "AI 接口请求失败")
		return
	}
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	videoAnalysisID := r.Header.Get("X-Canvas-Video-Analysis-ID")
	redactVideoFrames := path == "/chat/completions" && videoAnalysisID != ""
	if redactVideoFrames && !service.CanUseCanvasVideoAnalysis(videoAnalysisID, user.ID) {
		Fail(w, "视频分析已结束或不存在")
		return
	}
	channelGroups := user.Groups
	if len(channelGroups) == 0 {
		channelGroups = []string{user.PreferredGroup}
	}
	var channel model.ModelChannel
	var userChannelID string
	var groupFailures []apiGroupError
	for _, group := range channelGroups {
		channel, userChannelID, _, err = selectAIRequestChannelWithGroup(r, user, modelName, r.Header.Get("X-Model-Channel-ID"), r.Header.Get(userModelChannelHeader), true, group)
		if err == nil {
			break
		}
		// 选渠道失败是本站校验（分组不存在/未解锁/无渠道），属于安全文案，可直接展示。
		groupFailures = append(groupFailures, apiGroupError{Group: group, Message: err.Error()})
		log.Printf("AI proxy select channel failed: model=%s group=%s err=%v", modelName, group, err)
	}
	if err != nil {
		if len(groupFailures) > 1 {
			zh, _ := formatGroupFailures(groupFailures)
			Fail(w, zh)
		} else {
			Fail(w, err.Error())
		}
		return
	}
	credits := 0.0
	tokenBilling := false
	if userChannelID == "" {
		usage, costErr := service.ResolveModelUsageCostInContext(r.Context(), modelName, readAIRequestResolution(body, contentType))
		if costErr != nil {
			log.Printf("AI proxy read model cost failed: model=%s err=%v", modelName, costErr)
			Fail(w, "AI 接口请求失败")
			return
		}
		// 按 token 计费：先按估算预扣，响应后按真实 usage 多退少补。
		if usage.BillingMode == model.BillingModeToken {
			tokenBilling = true
			body = withStreamUsageRequested(body, channel.DisableStreamUsage)
			promptTokens, maxTokens := estimateTokenRequest(body, contentType)
			prices, priceErr := service.ResolveTokenPricesForPromptInContext(r.Context(), modelName, promptTokens)
			if priceErr != nil {
				log.Printf("AI proxy read token price failed: model=%s err=%v", modelName, priceErr)
				Fail(w, "模型未开放")
				return
			}
			credits = service.TokenUsageCredits(prices, promptTokens, maxTokens, 0)
		} else {
			credits = usage.Credits * float64(readAIRequestCount(body, contentType, false))
		}
	}
	if serveParameterTranslation(w, r, body, path, channel, user, credits, startedAt) {
		return
	}
	ctx := context.Background()
	if r.Header.Get("X-Canvas-Node-Request") == "true" {
		ctx = r.Context()
	}
	if ctx.Err() != nil {
		return
	}
	candidates := []model.ModelChannel{channel}
	if userChannelID == "" {
		candidates = service.ChannelFailoverCandidatesInContext(r.Context(), channel, modelName)
		if limit := service.ChannelRetryLimit() + 1; len(candidates) > limit {
			candidates = candidates[:limit]
		}
		// 一个渠道配置多个接口地址时，展开成多个候选，失败可按顺序切换地址。
		candidates = service.ExpandChannelBaseURLs(candidates)
	}
	setting := service.ChannelHealthSetting()
	requestBody := summarizeAIRequest(body, contentType, redactVideoFrames)
	consumed := false
	creditPath := ""
	refundCredits := func() {
		if credits > 0 && consumed && creditPath != "" && ctx.Err() == nil {
			if err := service.RefundUserCredits(user.ID, modelName, credits, creditPath, service.RequestBillingSnapshot(r.Context())); err != nil {
				log.Printf("AI proxy refund credits failed: user=%s model=%s credits=%g err=%v", user.ID, modelName, credits, err)
			}
		}
	}
	keyRetries := 0
	for index := 0; index < len(candidates); index++ {
		attemptChannel := candidates[index]
		lastCandidate := index == len(candidates)-1
		nextSameChannel := !lastCandidate && candidates[index+1].ID == attemptChannel.ID
		prepared, _, prepareErr := prepareAIProtocolRequest(aiProtocolRequest{
			mode: aiProtocolProxyRequest, body: body, contentType: contentType, modelName: modelName,
			channel: attemptChannel, endpoint: path, path: resolveAIProxyPath(attemptChannel, modelName, path),
		})
		if prepareErr != nil {
			log.Printf("AI proxy normalize %s request failed: model=%s channel=%s err=%v", prepared.failureLabel, modelName, attemptChannel.Name, prepareErr)
			message := "AI 接口请求失败"
			if prepared.failureLabel == "MiMo TTS" || prepared.failureLabel == "MiniMax TTS" || prepared.failureLabel == "AutoDL" {
				message = prepareErr.Error()
			}
			refundCredits()
			Fail(w, message)
			return
		}
		request, buildErr := http.NewRequestWithContext(ctx, http.MethodPost, service.BuildModelChannelURL(attemptChannel, prepared.path), bytes.NewReader(prepared.body))
		if buildErr != nil {
			log.Printf("AI proxy build request failed: url=%s err=%v", service.BuildModelChannelURL(attemptChannel, prepared.path), buildErr)
			refundCredits()
			Fail(w, "AI 接口请求失败")
			return
		}
		service.SetModelChannelAuthHeader(request, attemptChannel)
		if prepared.contentType != "" {
			request.Header.Set("Content-Type", prepared.contentType)
		}
		if credits > 0 && !consumed {
			if consumeErr := service.ConsumeUserCredits(user.ID, modelName, credits, prepared.path, service.RequestBillingSnapshot(r.Context())); consumeErr != nil {
				FailError(w, consumeErr)
				return
			}
			consumed = true
			creditPath = prepared.path
		}
		logContext := aiLogContext{
			StartedAt:       startedAt,
			Endpoint:        path,
			Method:          http.MethodPost,
			Model:           modelName,
			Channel:         attemptChannel,
			UserID:          user.ID,
			UserDisplayName: firstNonEmpty(user.DisplayName, user.Username),
			Credits:         credits,
			RequestBody:     requestBody,
		}
		response, doErr := service.HTTPClientForChannel(attemptChannel).Do(request)
		if doErr != nil {
			service.ReportChannelFailure(attemptChannel.ID, 0, doErr.Error())
			log.Printf("AI proxy request failed: url=%s channel=%s err=%v", request.URL.String(), attemptChannel.Name, doErr)
			if !lastCandidate && (shouldRetryAIChannel(0, setting) || (nextSameChannel && shouldRetrySameChannelURL(0))) {
				retryContext := logContext
				retryContext.Credits = 0
				saveAIProxyLog(retryContext, 0, "", doErr.Error())
				continue
			}
			refundCredits()
			saveAIProxyLog(logContext, 0, "", doErr.Error())
			Fail(w, "AI 接口请求失败")
			return
		}
		if response.StatusCode >= http.StatusBadRequest {
			payload, _ := io.ReadAll(io.LimitReader(response.Body, 256*1024))
			response.Body.Close()
			// 上游不支持 Responses API（404/405）时，回退到 Chat Completions 并转译回 Responses。
			// 只在原生转发明确失败时触发，原生支持 Responses 的渠道不受影响。
			if path == "/responses" && (response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusMethodNotAllowed) {
				if bridgeResponsesToChatCompletions(w, r, attemptChannel, body, contentType, modelName, user, credits, tokenBilling, logContext, ctx, refundCredits) {
					return
				}
			}
			multiKey := len(service.ChannelAPIKeys(attemptChannel)) > 1
			if !(multiKey && service.IsKeyPoolError(response.StatusCode)) {
				service.ReportChannelFailure(attemptChannel.ID, response.StatusCode, string(payload))
			}
			// Key 池：只冷却出问题的这个 Key
			service.MarkChannelAPIKeyFailed(attemptChannel.ID, request.Header.Get("Authorization"), response.StatusCode)
			if service.IsKeyPoolError(response.StatusCode) && service.ChannelHasAvailableKey(attemptChannel) && keyRetries < 4 {
				keyRetries++
				index-- // 同一渠道换下一个 Key 重试
				saveAIProxyLog(logContext, response.StatusCode, string(payload), strings.TrimSpace(string(payload)))
				continue
			}
			log.Printf("AI upstream error: url=%s channel=%s status=%d body=%s", request.URL.String(), attemptChannel.Name, response.StatusCode, strings.TrimSpace(string(payload)))
			if !lastCandidate && (shouldRetryAIChannel(response.StatusCode, setting) || (nextSameChannel && shouldRetrySameChannelURL(response.StatusCode))) {
				retryContext := logContext
				retryContext.Credits = 0
				saveAIProxyLog(retryContext, response.StatusCode, string(payload), strings.TrimSpace(string(payload)))
				log.Printf("AI proxy switch channel: model=%s status=%d from=%s next=%s", modelName, response.StatusCode, attemptChannel.Name, candidates[index+1].Name)
				continue
			}
			refundCredits()
			saveAIProxyLog(logContext, response.StatusCode, string(payload), strings.TrimSpace(string(payload)))
			// 上游原始报错只写入后台日志；用户只看到统一脱敏文案。
			message, _ := sanitizedAPIErrorMessage(response.StatusCode, string(payload))
			Fail(w, message)
			return
		}
		service.ReportChannelSuccess(attemptChannel.ID)
		w.Header().Set("X-Resolved-Channel-ID", attemptChannel.ID)
		if tokenBilling {
			capture := &tailCaptureWriter{ResponseWriter: w}
			serveAIResponse(capture, response, request, attemptChannel, logContext, refundCredits)
			if !capture.UpstreamFailed() {
				settleTokenBilling(r.Context(), capture.Tail(), user.ID, modelName, prepared.path, credits)
			}
			return
		}
		serveAIResponse(w, response, request, attemptChannel, logContext, refundCredits)
		return
	}
	refundCredits()
	Fail(w, "AI 接口请求失败")
}

// shouldRetrySameChannelURL 判断是否值得换同一渠道的下一个地址（多 URL 池）。
func shouldRetrySameChannelURL(status int) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
		return true
	}
	return status >= http.StatusInternalServerError || status == 0
}

// shouldRetryAIChannel 判断某个状态码是否值得换号重试。
func shouldRetryAIChannel(status int, setting model.ChannelHealthSetting) bool {
	switch status {
	case http.StatusUnauthorized, http.StatusPaymentRequired, http.StatusForbidden, http.StatusTooManyRequests:
		return true
	}
	if status >= http.StatusInternalServerError || status == 0 {
		return setting.TimeoutRetry
	}
	return false
}

func geminiStreamRequested(body []byte) bool {
	var payload struct {
		Stream *bool `json:"stream"`
	}
	return json.Unmarshal(body, &payload) == nil && payload.Stream != nil && *payload.Stream
}

// tailCaptureWriter 透传响应并保留末尾片段，供 token 用量结算使用。
type tailCaptureWriter struct {
	http.ResponseWriter
	buf          []byte
	upstreamFail bool
}

const tailCaptureLimit = 128 * 1024

func (t *tailCaptureWriter) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	if len(t.buf) > tailCaptureLimit {
		t.buf = t.buf[len(t.buf)-tailCaptureLimit:]
	}
	return t.ResponseWriter.Write(p)
}

func (t *tailCaptureWriter) Flush() {
	if flusher, ok := t.ResponseWriter.(http.Flusher); ok {
		flusher.Flush()
	}
}

// UpstreamFailed 表示上游在 200 的流式响应里下发了 error 事件（繁忙/限流常见）。
func (t *tailCaptureWriter) UpstreamFailed() bool { return t.upstreamFail }

func (t *tailCaptureWriter) Tail() []byte { return t.buf }

// withStreamUsageRequested 为流式请求补上 include_usage，保证能拿到 usage 结算。
func withStreamUsageRequested(body []byte, disable bool) []byte {
	if disable || len(body) == 0 {
		return body
	}
	var payload map[string]any
	if err := json.Unmarshal(body, &payload); err != nil {
		return body
	}
	stream, _ := payload["stream"].(bool)
	if !stream {
		return body
	}
	options, _ := payload["stream_options"].(map[string]any)
	if options == nil {
		options = map[string]any{}
	}
	options["include_usage"] = true
	payload["stream_options"] = options
	updated, err := json.Marshal(payload)
	if err != nil {
		return body
	}
	return updated
}

var (
	promptTokensPattern     = regexp.MustCompile(`"prompt_tokens"\s*:\s*(\d+)`)
	completionTokensPattern = regexp.MustCompile(`"completion_tokens"\s*:\s*(\d+)`)
	cachedTokensPattern     = regexp.MustCompile(`"cached_tokens"\s*:\s*(\d+)`)
)

// parseTokenUsage 从响应尾部（含流式 SSE）提取最后一次 usage。
func parseTokenUsage(tail []byte) (prompt, completion, cached int, ok bool) {
	last := func(pattern *regexp.Regexp) int {
		matches := pattern.FindAllSubmatch(tail, -1)
		if len(matches) == 0 {
			return 0
		}
		value, _ := strconv.Atoi(string(matches[len(matches)-1][1]))
		return value
	}
	prompt = last(promptTokensPattern)
	completion = last(completionTokensPattern)
	cached = last(cachedTokensPattern)
	if prompt <= 0 && completion <= 0 {
		return 0, 0, 0, false
	}
	return prompt, completion, cached, true
}

// estimateTokenRequest 粗估提示词 token 与输出上限，用于预扣。
func estimateTokenRequest(body []byte, contentType string) (promptTokens int, maxTokens int) {
	maxTokens = 1024
	var payload struct {
		Messages []struct {
			Role    string          `json:"role"`
			Content json.RawMessage `json:"content"`
		} `json:"messages"`
		MaxTokens           *int `json:"max_tokens"`
		MaxCompletionTokens *int `json:"max_completion_tokens"`
	}
	if json.Unmarshal(body, &payload) != nil {
		return 512, maxTokens
	}
	runes := 0
	for _, message := range payload.Messages {
		runes += len([]rune(message.Role)) + len([]rune(string(message.Content)))
	}
	promptTokens = runes / 2
	if promptTokens < 16 {
		promptTokens = 16
	}
	if payload.MaxCompletionTokens != nil && *payload.MaxCompletionTokens > 0 {
		maxTokens = *payload.MaxCompletionTokens
	} else if payload.MaxTokens != nil && *payload.MaxTokens > 0 {
		maxTokens = *payload.MaxTokens
	}
	if maxTokens > 4096 {
		maxTokens = 4096
	}
	return promptTokens, maxTokens
}

// settleTokenBilling 按实际 token 用量结算：预扣多退少补。
func settleTokenBilling(ctx context.Context, tail []byte, userID, modelName, path string, prepaid float64) {
	prompt, completion, cached, ok := parseTokenUsage(tail)
	if !ok {
		log.Printf("AI token billing skipped: model=%s user=%s no usage in response", modelName, userID)
		return
	}
	prices, err := service.ResolveTokenPricesForPromptInContext(ctx, modelName, prompt)
	if err != nil {
		log.Printf("AI token billing price failed: model=%s err=%v", modelName, err)
		return
	}
	actual := service.TokenUsageCredits(prices, prompt, completion, cached)
	delta := math.Round((actual-prepaid)*1e6) / 1e6
	snapshot := service.RequestBillingSnapshot(ctx)
	if delta > 0 {
		if err := service.ConsumeUserCredits(userID, modelName, delta, path, snapshot); err != nil {
			log.Printf("AI token settle consume failed: user=%s model=%s delta=%g err=%v", userID, modelName, delta, err)
			return
		}
	} else if delta < 0 {
		if err := service.RefundUserCredits(userID, modelName, -delta, path, snapshot); err != nil {
			log.Printf("AI token settle refund failed: user=%s model=%s delta=%g err=%v", userID, modelName, delta, err)
			return
		}
	}
	service.RecordModelTokenUsage(userID, modelName, prompt, completion, cached)
	log.Printf("AI token settle: model=%s prompt=%d completion=%d cached=%d prepaid=%g actual=%g", modelName, prompt, completion, cached, prepaid, actual)
}

type aiLogContext struct {
	StartedAt       time.Time
	Endpoint        string
	Method          string
	Model           string
	Channel         model.ModelChannel
	UserID          string
	UserDisplayName string
	Credits         float64
	RequestBody     string
	OutcomeKnown    bool
}

func copyAIResponse(w http.ResponseWriter, request *http.Request, channel model.ModelChannel, logContext aiLogContext, onFailure func()) {
	response, err := service.HTTPClientForChannel(channel).Do(request)
	if err != nil {
		log.Printf("AI proxy request failed: url=%s err=%v", request.URL.String(), err)
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, 0, "", err.Error())
		Fail(w, "AI 接口请求失败")
		return
	}
	serveAIResponse(w, response, request, channel, logContext, onFailure)
}

// serveAIResponse 处理已拿到上游响应后的流程，供单次请求与换号重试共用。
func serveAIResponse(w http.ResponseWriter, response *http.Response, request *http.Request, channel model.ModelChannel, logContext aiLogContext, onFailure func()) {
	defer response.Body.Close()

	if response.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(response.Body, 256*1024))
		log.Printf("AI upstream error: url=%s status=%d body=%s", request.URL.String(), response.StatusCode, strings.TrimSpace(string(payload)))
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, response.StatusCode, string(payload), strings.TrimSpace(string(payload)))
		// 上游原始报错只写入后台日志；用户只看到统一脱敏文案。
		message, _ := sanitizedAPIErrorMessage(response.StatusCode, string(payload))
		Fail(w, message)
		return
	}

	if copyAIProtocolResponse(w, response, request, channel, logContext, onFailure) {
		return
	}

	for key, values := range response.Header {
		if strings.EqualFold(key, "Content-Length") {
			continue
		}
		for _, value := range values {
			w.Header().Add(key, value)
		}
	}
	w.WriteHeader(response.StatusCode)
	stream := newBusyStreamReader(response.Body)
	responseBody := copyAIResponseBody(w, stream, !strings.HasPrefix(strings.ToLower(response.Header.Get("Content-Type")), "video/"))
	if stream.busy {
		// 上游用 200 的流下发限流错误：补标准错误事件后收尾，避免客户端只看到断流。
		if capture, ok := w.(*tailCaptureWriter); ok {
			capture.upstreamFail = true
		}
		writeUpstreamErrorEvent(w, logContext.Endpoint == "/responses")
		if onFailure != nil {
			onFailure()
		}
		saveAIProxyLog(logContext, http.StatusServiceUnavailable, responseBody, service.UpstreamRateLimitText())
		return
	}
	saveAIProxyLog(logContext, response.StatusCode, responseBody, "")
}

func copyAIResponseBody(w http.ResponseWriter, body io.Reader, capture bool) string {
	flusher, canFlush := w.(http.Flusher)
	buffer := make([]byte, 32*1024)
	var logBuffer strings.Builder
	for {
		n, err := body.Read(buffer)
		if n > 0 {
			if _, writeErr := w.Write(buffer[:n]); writeErr != nil {
				return logBuffer.String()
			}
			if capture && logBuffer.Len() < 64*1024 {
				_, _ = logBuffer.Write(buffer[:min(n, 64*1024-logBuffer.Len())])
			}
			if canFlush {
				flusher.Flush()
			}
		}
		if err != nil {
			return logBuffer.String()
		}
	}
}

// busyStreamReader 原样透传上游流，同时识别流里的 SSE 错误事件（上游 200 + error 的繁忙场景）。
type busyStreamReader struct {
	io.Reader
	pending []byte
	busy    bool
}

func newBusyStreamReader(body io.Reader) *busyStreamReader {
	return &busyStreamReader{Reader: body}
}

func (s *busyStreamReader) Read(p []byte) (int, error) {
	n, err := s.Reader.Read(p)
	if n > 0 && !s.busy {
		s.pending = append(s.pending, p[:n]...)
		for {
			index := bytes.IndexByte(s.pending, '\n')
			if index < 0 {
				break
			}
			line := string(s.pending[:index])
			s.pending = s.pending[index+1:]
			if upstreamStreamBusy(line) {
				s.busy = true
				break
			}
		}
		if len(s.pending) > 64*1024 {
			s.pending = nil
		}
	}
	return n, err
}

// upstreamStreamBusy 只认 data: 行里顶层带 error 对象的事件，避免正文提到繁忙就误判。
func upstreamStreamBusy(line string) bool {
	trimmed := strings.TrimSpace(line)
	if !strings.HasPrefix(trimmed, "data:") {
		return false
	}
	payload := strings.TrimSpace(strings.TrimPrefix(trimmed, "data:"))
	if !strings.HasPrefix(payload, "{") {
		return false
	}
	var body struct {
		Error json.RawMessage `json:"error"`
	}
	if json.Unmarshal([]byte(payload), &body) != nil {
		return false
	}
	if len(body.Error) == 0 || string(body.Error) == "null" || string(body.Error) == "{}" {
		return false
	}
	return service.UpstreamRateLimitReason(payload) != ""
}

// writeUpstreamErrorEvent 上游在流里报错后，补一个客户端能识别的错误事件并收尾。
func writeUpstreamErrorEvent(w io.Writer, responses bool) {
	message := service.UpstreamRateLimitText()
	if responses {
		payload, err := json.Marshal(map[string]any{
			"type": "response.failed",
			"response": map[string]any{
				"status": "failed",
				"error":  map[string]any{"code": "upstream_error", "message": message},
			},
		})
		if err == nil {
			_, _ = io.WriteString(w, "event: response.failed\ndata: "+string(payload)+"\n\n")
		}
		return
	}
	payload, err := json.Marshal(map[string]any{
		"error": map[string]any{"message": message, "type": "upstream_error", "code": "upstream_error"},
	})
	if err != nil {
		return
	}
	_, _ = io.WriteString(w, "data: "+string(payload)+"\n\ndata: [DONE]\n\n")
}
func saveAIProxyLog(context aiLogContext, status int, responseBody string, errorMessage string) {
	if context.StartedAt.IsZero() {
		context.StartedAt = time.Now()
	}
	if service.IsGeminiChannel(context.Channel) {
		if context.Endpoint == "/images/generations" || context.Endpoint == "/images/edits" || context.Endpoint == "/audio/speech" {
			responseBody = "[redacted Gemini media response]"
		} else if strings.TrimSpace(responseBody) != "" {
			responseBody = summarizeAIRequest([]byte(responseBody), "application/json")
		}
	}
	service.SaveAICallLog(service.AICallLogInput{
		UserID:          context.UserID,
		UserDisplayName: context.UserDisplayName,
		Endpoint:        context.Endpoint,
		Method:          context.Method,
		Model:           context.Model,
		ChannelID:       context.Channel.ID,
		ChannelName:     context.Channel.Name,
		Status:          status,
		DurationMs:      time.Since(context.StartedAt).Milliseconds(),
		Credits:         context.Credits,
		RequestBody:     context.RequestBody,
		ResponseBody:    responseBody,
		Error:           errorMessage,
		OutcomeKnown:    context.OutcomeKnown,
	})
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func summarizeAIRequest(body []byte, contentType string, redactVideoFrames ...bool) string {
	if strings.HasPrefix(contentType, "multipart/form-data") {
		return summarizeMultipartAIRequest(body, contentType)
	}
	var payload any
	if err := json.Unmarshal(body, &payload); err == nil {
		redactLargeImages(&payload, len(redactVideoFrames) > 0 && redactVideoFrames[0])
		if encoded, err := json.MarshalIndent(payload, "", "  "); err == nil {
			return string(encoded)
		}
	}
	return string(body)
}

func summarizeQueryParams(values map[string][]string) string {
	if len(values) == 0 {
		return ""
	}
	encoded, _ := json.MarshalIndent(values, "", "  ")
	return string(encoded)
}

func summarizeMultipartAIRequest(body []byte, contentType string) string {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return "multipart/form-data"
	}
	form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(32 << 20)
	if err != nil {
		return "multipart/form-data"
	}
	defer form.RemoveAll()
	summary := map[string]any{"fields": form.Value}
	files := []map[string]any{}
	for field, headers := range form.File {
		for _, header := range headers {
			files = append(files, map[string]any{"field": field, "filename": header.Filename, "size": header.Size, "contentType": header.Header.Get("Content-Type")})
		}
	}
	summary["files"] = files
	encoded, _ := json.MarshalIndent(summary, "", "  ")
	return string(encoded)
}

func readUpstreamAIErrorMessage(body []byte, statusCode int) string {
	var payload struct {
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
		Msg     string `json:"msg"`
		Message string `json:"message"`
	}
	message := ""
	if len(body) > 0 && json.Unmarshal(body, &payload) == nil {
		if payload.Error != nil && strings.TrimSpace(payload.Error.Message) != "" {
			message = payload.Error.Message
		} else if strings.TrimSpace(payload.Msg) != "" {
			message = payload.Msg
		} else {
			message = payload.Message
		}
	}
	// 上游繁忙/限流统一成「上游限流」，其余地址信息脱敏后再回显。
	if reason := service.UpstreamRateLimitReason(message); reason != "" {
		return reason
	}
	if message = service.RedactUpstreamText(strings.TrimSpace(message)); message != "" {
		return message
	}
	if statusCode > 0 {
		return fmt.Sprintf("AI 接口请求失败：%d", statusCode)
	}
	return "AI 接口请求失败"
}

func redactLargeImages(value *any, redactVideoFrames bool) {
	switch typed := (*value).(type) {
	case map[string]any:
		if redactVideoFrames {
			if inline, ok := typed["inlineData"].(map[string]any); ok {
				mimeType, _ := inline["mimeType"].(string)
				if data, ok := inline["data"].(string); ok && strings.HasPrefix(mimeType, "image/") {
					inline["data"] = fmt.Sprintf("[redacted media/string len=%d]", len(data))
				}
			}
		}
		for key, item := range typed {
			if text, ok := item.(string); ok && (strings.HasPrefix(text, "data:image/") || strings.HasPrefix(text, "data:video/") || strings.HasPrefix(text, "data:audio/") || len(text) > 2048 && looksLikeBase64(text)) {
				typed[key] = fmt.Sprintf("[redacted media/string len=%d]", len(text))
				continue
			}
			redactLargeImages(&item, redactVideoFrames)
			typed[key] = item
		}
	case []any:
		for index, item := range typed {
			redactLargeImages(&item, redactVideoFrames)
			typed[index] = item
		}
	}
}

func looksLikeBase64(value string) bool {
	for _, char := range value[:min(len(value), 200)] {
		if !(char >= 'A' && char <= 'Z' || char >= 'a' && char <= 'z' || char >= '0' && char <= '9' || char == '+' || char == '/' || char == '=') {
			return false
		}
	}
	return true
}

func readAIRequest(r *http.Request) ([]byte, string, string, error) {
	contentType := r.Header.Get("Content-Type")
	body, err := io.ReadAll(r.Body)
	if err != nil {
		return nil, "", "", err
	}
	modelName := ""
	if strings.HasPrefix(contentType, "multipart/form-data") {
		modelName = readMultipartModel(body, contentType)
	} else {
		var payload struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal(body, &payload)
		modelName = payload.Model
	}
	if strings.TrimSpace(modelName) == "" {
		return nil, "", "", errMissingModel
	}
	return body, contentType, modelName, nil
}

func readMultipartModel(body []byte, contentType string) string {
	_, params, err := mime.ParseMediaType(contentType)
	if err != nil {
		return ""
	}
	reader := multipart.NewReader(bytes.NewReader(body), params["boundary"])
	form, err := reader.ReadForm(32 << 20)
	if err != nil {
		return ""
	}
	defer form.RemoveAll()
	if values := form.Value["model"]; len(values) > 0 {
		return values[0]
	}
	return ""
}

func readAIRequestCount(body []byte, contentType string, video bool) int {
	count := 1
	var videoPayload map[string]any
	if strings.HasPrefix(contentType, "multipart/form-data") {
		_, params, err := mime.ParseMediaType(contentType)
		if err != nil {
			return count
		}
		form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(32 << 20)
		if err != nil {
			return count
		}
		defer form.RemoveAll()
		if video {
			count = 0
			for _, field := range []string{"seconds", "duration"} {
				if values := form.Value[field]; len(values) > 0 {
					if _, err := fmt.Sscan(values[0], &count); err == nil && count != 0 {
						break
					}
				}
			}
		} else if values := form.Value["n"]; len(values) > 0 {
			_, _ = fmt.Sscan(values[0], &count)
		}
	} else if video {
		count = 0
		if json.Unmarshal(body, &videoPayload) == nil {
			for _, field := range []string{"seconds", "duration", "parameters.durationSeconds"} {
				if _, err := fmt.Sscan(readStringPath(videoPayload, field), &count); err == nil && count != 0 {
					break
				}
			}
		}
	} else {
		var payload struct {
			N int `json:"n"`
		}
		_ = json.Unmarshal(body, &payload)
		count = payload.N
	}
	if video && count == -1 {
		return 15
	}
	if video && count < 1 {
		frames := readIntPath(videoPayload, "num_frames")
		frameRate := readIntPath(videoPayload, "frame_rate")
		if frames > 1 && frameRate > 0 {
			count = (frames - 1 + frameRate - 1) / frameRate
		}
	}
	if count < 1 {
		return 1
	}
	return count
}

func readAIRequestResolution(body []byte, contentType string) string {
	if strings.HasPrefix(contentType, "multipart/form-data") {
		_, params, err := mime.ParseMediaType(contentType)
		if err != nil {
			return ""
		}
		form, err := multipart.NewReader(bytes.NewReader(body), params["boundary"]).ReadForm(32 << 20)
		if err != nil {
			return ""
		}
		defer form.RemoveAll()
		for _, field := range []string{"resolution_name", "resolution"} {
			if values := form.Value[field]; len(values) > 0 {
				return values[0]
			}
		}
		return ""
	}
	var payload map[string]any
	if json.Unmarshal(body, &payload) != nil {
		return ""
	}
	return firstNonEmpty(
		readStringPath(payload, "resolution_name"),
		readStringPath(payload, "resolution"),
		readStringPath(payload, "parameters.resolution"),
		readStringPath(payload, "_parameterTranslation.variables.resolution"),
	)
}

func resolveAIProxyURL(channel model.ModelChannel, modelName string, path string) string {
	for _, adapter := range builtinAIProtocols {
		if adapter.url != nil {
			if resolved, ok := adapter.url(channel, modelName, path); ok {
				return resolved
			}
		}
	}
	return service.BuildModelChannelURL(channel, path)
}

func agnesVideoQueryID(modelName string, path string) (string, bool) {
	if !isAgnesVideoModel(modelName) || !strings.HasPrefix(path, "/videos/") || strings.HasSuffix(path, "/content") {
		return "", false
	}
	id := strings.TrimPrefix(path, "/videos/")
	if strings.HasPrefix(id, "video_") {
		return id, true
	}
	return "", false
}

func resolveAIProxyPath(channel model.ModelChannel, modelName string, path string) string {
	for _, adapter := range builtinAIProtocols {
		if adapter.path != nil {
			if resolved, ok := adapter.path(channel, modelName, path); ok {
				return resolved
			}
		}
	}
	return path
}

func isCogVideoX3Model(modelName string) bool {
	return strings.EqualFold(strings.TrimSpace(modelName), "cogvideox-3")
}

func isAgnesVideoModel(modelName string) bool {
	return strings.Contains(strings.ToLower(strings.TrimSpace(modelName)), "agnes-video")
}

var errMissingModel = &aiError{"缺少模型名称"}

type aiError struct {
	message string
}

func (err *aiError) Error() string {
	return err.message
}
