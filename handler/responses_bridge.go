package handler

import (
	"bufio"
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/service"
)

// 本文件实现 OpenAI Responses API -> Chat Completions 的回退桥接。
// 仅在 /v1/responses 原生转发返回 404/405（上游不支持 Responses）时触发。
// 原生支持 Responses 的渠道完全不受影响。

func newResponsesID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("resp_%d", time.Now().UnixNano())
	}
	return "resp_" + hex.EncodeToString(b)
}

func newBridgeItemID(prefix string) string {
	b := make([]byte, 12)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("%s_%d", prefix, time.Now().UnixNano())
	}
	return prefix + "_" + hex.EncodeToString(b)
}

func upstreamModelName(channel model.ModelChannel, modelName string) string {
	if len(channel.ModelMapping) > 0 {
		if up := strings.TrimSpace(channel.ModelMapping[modelName]); up != "" {
			return up
		}
	}
	return modelName
}

// bridgeResponsesToChatCompletions 把一次 Responses 请求改写成 Chat Completions
// 请求发往同一渠道，并把结果转回 Responses 格式。返回 true 表示已写出响应。
func bridgeResponsesToChatCompletions(
	w http.ResponseWriter,
	r *http.Request,
	channel model.ModelChannel,
	body []byte,
	contentType string,
	modelName string,
	user model.AuthUser,
	credits float64,
	tokenBilling bool,
	logContext aiLogContext,
	ctx context.Context,
	refund func(),
) bool {
	chatBody, wantStream, err := responsesRequestToChatCompletions(body, modelName, channel)
	if err != nil {
		log.Printf("responses bridge convert request failed: model=%s err=%v", modelName, err)
		return false
	}
	if tokenBilling {
		chatBody = withStreamUsageRequested(chatBody, channel.DisableStreamUsage)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, service.BuildModelChannelURL(channel, "/chat/completions"), bytes.NewReader(chatBody))
	if err != nil {
		log.Printf("responses bridge build request failed: model=%s err=%v", modelName, err)
		return false
	}
	service.SetModelChannelAuthHeader(req, channel)
	req.Header.Set("Content-Type", "application/json")

	upstream, doErr := service.HTTPClientForChannel(channel).Do(req)
	if doErr != nil {
		log.Printf("responses bridge upstream failed: model=%s err=%v", modelName, doErr)
		if refund != nil {
			refund()
		}
		saveAIProxyLog(logContext, 0, "", doErr.Error())
		Fail(w, "AI 接口请求失败")
		return true
	}
	defer upstream.Body.Close()

	if upstream.StatusCode >= http.StatusBadRequest {
		payload, _ := io.ReadAll(io.LimitReader(upstream.Body, 256*1024))
		log.Printf("responses bridge upstream error: status=%d body=%s", upstream.StatusCode, strings.TrimSpace(string(payload)))
		if refund != nil {
			refund()
		}
		saveAIProxyLog(logContext, upstream.StatusCode, string(payload), strings.TrimSpace(string(payload)))
		msg, _ := sanitizedAPIErrorMessage(upstream.StatusCode, string(payload))
		Fail(w, msg)
		return true
	}
	service.ReportChannelSuccess(channel.ID)
	w.Header().Set("X-Resolved-Channel-ID", channel.ID)

	responseID := newResponsesID()
	createdAt := time.Now().Unix()

	if wantStream {
		tail, failure := streamChatToResponses(w, upstream.Body, modelName, responseID, createdAt)
		if failure != "" {
			// 上游中途限流：已告诉客户端 response.failed，这里退费并按失败记录。
			if refund != nil {
				refund()
			}
			saveAIProxyLog(logContext, http.StatusServiceUnavailable, "[responses bridged via chat completions]", failure)
			return true
		}
		if tokenBilling {
			settleTokenBilling(ctx, tail, user.ID, modelName, "/responses", credits)
		}
		saveAIProxyLog(logContext, upstream.StatusCode, "[responses bridged via chat completions]", "")
		return true
	}

	raw, _ := io.ReadAll(io.LimitReader(upstream.Body, 64*1024*1024))
	out, convErr := chatCompletionToResponsesObject(raw, modelName, responseID, createdAt)
	if convErr != nil {
		log.Printf("responses bridge convert response failed: model=%s err=%v", modelName, convErr)
		if refund != nil {
			refund()
		}
		Fail(w, "AI 接口请求失败")
		return true
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(out)
	if tokenBilling {
		settleTokenBilling(ctx, raw, user.ID, modelName, "/responses", credits)
	}
	saveAIProxyLog(logContext, upstream.StatusCode, "[responses bridged via chat completions]", "")
	return true
}

// responsesRequestToChatCompletions 把 Responses 请求体转换为 Chat Completions 请求体。
func responsesRequestToChatCompletions(body []byte, modelName string, channel model.ModelChannel) ([]byte, bool, error) {
	var in map[string]any
	if err := json.Unmarshal(body, &in); err != nil {
		return nil, false, err
	}
	wantStream, _ := in["stream"].(bool)
	out := map[string]any{
		"model":  upstreamModelName(channel, modelName),
		"stream": wantStream,
	}
	var messages []any
	if instructions, ok := in["instructions"].(string); ok && strings.TrimSpace(instructions) != "" {
		messages = append(messages, map[string]any{"role": "system", "content": instructions})
	}
	switch v := in["input"].(type) {
	case string:
		messages = append(messages, map[string]any{"role": "user", "content": v})
	case []any:
		for _, item := range v {
			m, ok := item.(map[string]any)
			if !ok {
				continue
			}
			switch typ, _ := m["type"].(string); typ {
			case "", "message":
				role, _ := m["role"].(string)
				if role == "developer" {
					role = "system"
				}
				if role == "" {
					role = "user"
				}
				messages = append(messages, map[string]any{"role": role, "content": convertResponsesContentToChat(m["content"])})
			case "function_call":
				callID, _ := m["call_id"].(string)
				name, _ := m["name"].(string)
				args, _ := m["arguments"].(string)
				messages = append(messages, map[string]any{
					"role":    "assistant",
					"content": "",
					"tool_calls": []any{map[string]any{
						"id": callID, "type": "function",
						"function": map[string]any{"name": name, "arguments": args},
					}},
				})
			case "function_call_output":
				callID, _ := m["call_id"].(string)
				messages = append(messages, map[string]any{"role": "tool", "tool_call_id": callID, "content": stringifyToolOutput(m["output"])})
			}
		}
	}
	if len(messages) == 0 {
		messages = append(messages, map[string]any{"role": "user", "content": ""})
	}
	out["messages"] = messages

	if tools, ok := in["tools"].([]any); ok && len(tools) > 0 {
		chatTools := make([]any, 0, len(tools))
		for _, t := range tools {
			tm, ok := t.(map[string]any)
			if !ok {
				continue
			}
			if typ, _ := tm["type"].(string); typ == "function" {
				fn := map[string]any{}
				if name, ok := tm["name"]; ok {
					fn["name"] = name
				}
				if desc, ok := tm["description"]; ok {
					fn["description"] = desc
				}
				if params, ok := tm["parameters"]; ok {
					fn["parameters"] = params
				}
				chatTools = append(chatTools, map[string]any{"type": "function", "function": fn})
			}
		}
		if len(chatTools) > 0 {
			out["tools"] = chatTools
		}
	}
	if tc, ok := in["tool_choice"]; ok {
		out["tool_choice"] = convertToolChoice(tc)
	}
	if par, ok := in["parallel_tool_calls"].(bool); ok {
		out["parallel_tool_calls"] = par
	}
	if mo, ok := in["max_output_tokens"].(float64); ok && mo > 0 {
		out["max_tokens"] = int(mo)
	} else if mt, ok := in["max_tokens"].(float64); ok && mt > 0 {
		out["max_tokens"] = int(mt)
	}
	for _, k := range []string{"temperature", "top_p"} {
		if val, ok := in[k]; ok {
			out[k] = val
		}
	}
	if reasoning, ok := in["reasoning"].(map[string]any); ok {
		if effort, ok := reasoning["effort"].(string); ok && effort != "" && effort != "none" {
			out["reasoning_effort"] = effort
		}
	}
	b, err := json.Marshal(out)
	return b, wantStream, err
}

func convertResponsesContentToChat(content any) any {
	switch v := content.(type) {
	case string:
		return v
	case []any:
		parts := make([]any, 0, len(v))
		for _, p := range v {
			pm, ok := p.(map[string]any)
			if !ok {
				continue
			}
			switch typ, _ := pm["type"].(string); typ {
			case "input_text", "text", "output_text":
				if text, ok := pm["text"].(string); ok {
					parts = append(parts, map[string]any{"type": "text", "text": text})
				}
			case "input_image", "image_url":
				url := ""
				if s, ok := pm["image_url"].(string); ok {
					url = s
				} else if mu, ok := pm["image_url"].(map[string]any); ok {
					if s, ok := mu["url"].(string); ok {
						url = s
					}
				}
				if url != "" {
					parts = append(parts, map[string]any{"type": "image_url", "image_url": map[string]any{"url": url}})
				}
			}
		}
		if len(parts) == 0 {
			return ""
		}
		return parts
	default:
		return ""
	}
}

func stringifyToolOutput(output any) string {
	if s, ok := output.(string); ok {
		return s
	}
	if b, err := json.Marshal(output); err == nil {
		return string(b)
	}
	return ""
}

func convertToolChoice(tc any) any {
	switch v := tc.(type) {
	case string:
		return v
	case map[string]any:
		if typ, _ := v["type"].(string); typ == "function" {
			name, _ := v["name"].(string)
			if name == "" {
				if fn, ok := v["function"].(map[string]any); ok {
					name, _ = fn["name"].(string)
				}
			}
			if name != "" {
				return map[string]any{"type": "function", "function": map[string]any{"name": name}}
			}
		}
	}
	return tc
}

type chatCompletionPayload struct {
	Choices []struct {
		Message struct {
			Role      string          `json:"role"`
			Content   json.RawMessage `json:"content"`
			ToolCalls []struct {
				ID       string `json:"id"`
				Type     string `json:"type"`
				Function struct {
					Name      string `json:"name"`
					Arguments string `json:"arguments"`
				} `json:"function"`
			} `json:"tool_calls"`
		} `json:"message"`
	} `json:"choices"`
	Usage struct {
		PromptTokens     int `json:"prompt_tokens"`
		CompletionTokens int `json:"completion_tokens"`
		TotalTokens      int `json:"total_tokens"`
	} `json:"usage"`
}

func chatContentText(raw json.RawMessage) string {
	if len(raw) == 0 {
		return ""
	}
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}
	var parts []map[string]any
	if json.Unmarshal(raw, &parts) == nil {
		var b strings.Builder
		for _, p := range parts {
			if text, ok := p["text"].(string); ok {
				b.WriteString(text)
			}
		}
		return b.String()
	}
	return ""
}

// chatCompletionToResponsesObject 把非流式 Chat Completions 响应转换为 Responses 对象。
func chatCompletionToResponsesObject(raw []byte, modelName, responseID string, createdAt int64) ([]byte, error) {
	var cc chatCompletionPayload
	if err := json.Unmarshal(raw, &cc); err != nil {
		return nil, err
	}
	output := make([]any, 0, 2)
	if len(cc.Choices) > 0 {
		msg := cc.Choices[0].Message
		text := chatContentText(msg.Content)
		if strings.TrimSpace(text) != "" || len(msg.ToolCalls) == 0 {
			output = append(output, map[string]any{
				"type": "message", "id": newBridgeItemID("msg"), "status": "completed", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": text, "annotations": []any{}, "logprobs": []any{}}},
			})
		}
		for _, tc := range msg.ToolCalls {
			output = append(output, map[string]any{
				"type": "function_call", "id": newBridgeItemID("fc"), "status": "completed",
				"call_id": tc.ID, "name": tc.Function.Name, "arguments": tc.Function.Arguments,
			})
		}
	}
	resp := map[string]any{
		"id": responseID, "object": "response", "created_at": createdAt, "model": modelName,
		"status": "completed", "output": output,
		"usage": map[string]any{
			"input_tokens": cc.Usage.PromptTokens, "output_tokens": cc.Usage.CompletionTokens, "total_tokens": cc.Usage.TotalTokens,
		},
	}
	return json.Marshal(resp)
}

// streamChatToResponses 把上游 Chat Completions 的 SSE 转换成 Responses SSE 事件流。
// 返回值分别是上游原始片段与失败文案（为空表示正常结束）。
func streamChatToResponses(w http.ResponseWriter, body io.Reader, modelName, responseID string, createdAt int64) ([]byte, string) {
	flusher, _ := w.(http.Flusher)
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	seq := 0
	send := func(typ string, obj map[string]any) {
		obj["type"] = typ
		obj["sequence_number"] = seq
		seq++
		data, err := json.Marshal(obj)
		if err != nil {
			return
		}
		fmt.Fprintf(w, "event: %s\ndata: %s\n\n", typ, data)
		if flusher != nil {
			flusher.Flush()
		}
	}

	send("response.created", map[string]any{
		"response": map[string]any{
			"id": responseID, "object": "response", "created_at": createdAt,
			"model": modelName, "status": "in_progress", "output": []any{},
		},
	})

	var textBuf strings.Builder
	messageStarted := false
	messageItemID := ""
	messageIndex := 0
	nextIndex := 0

	type toolState struct {
		itemID   string
		callID   string
		name     string
		args     strings.Builder
		outIndex int
		added    bool
	}
	tools := map[int]*toolState{}
	var toolOrder []int

	var rawTail strings.Builder
	scanner := bufio.NewScanner(body)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)

	upstreamFailure := ""
	handleChunk := func(line string) bool {
		if !strings.HasPrefix(line, "data:") {
			return true
		}
		payload := strings.TrimSpace(line[5:])
		if payload == "" {
			return true
		}
		if payload == "[DONE]" {
			return false
		}
		if rawTail.Len() < 512*1024 {
			rawTail.WriteString(payload)
			rawTail.WriteByte('\n')
		}
		var chunk map[string]any
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			return true
		}
		// 上游繁忙时可能先给 200 的流、再塞一条 error 事件，这里转成 response.failed。
		if raw, ok := chunk["error"]; ok && raw != nil {
			upstreamFailure = service.UpstreamRateLimitReason(payload)
			if upstreamFailure == "" {
				upstreamFailure = "AI 接口请求失败"
			}
			return false
		}
		choices, _ := chunk["choices"].([]any)
		if len(choices) == 0 {
			return true
		}
		c, _ := choices[0].(map[string]any)
		delta, _ := c["delta"].(map[string]any)
		if delta == nil {
			return true
		}
		if content, ok := delta["content"].(string); ok && content != "" {
			if !messageStarted {
				messageStarted = true
				messageItemID = newBridgeItemID("msg")
				messageIndex = nextIndex
				nextIndex++
				send("response.output_item.added", map[string]any{
					"output_index": messageIndex,
					"item": map[string]any{"type": "message", "id": messageItemID, "status": "in_progress", "role": "assistant", "content": []any{}},
				})
				send("response.content_part.added", map[string]any{
					"item_id": messageItemID, "output_index": messageIndex, "content_index": 0,
					"part": map[string]any{"type": "output_text", "text": "", "annotations": []any{}, "logprobs": []any{}},
				})
			}
			textBuf.WriteString(content)
			send("response.output_text.delta", map[string]any{
				"item_id": messageItemID, "output_index": messageIndex, "content_index": 0, "delta": content,
			})
		}
		if tcs, ok := delta["tool_calls"].([]any); ok {
			for _, t := range tcs {
				tm, ok := t.(map[string]any)
				if !ok {
					continue
				}
				idx := 0
				if f, ok := tm["index"].(float64); ok {
					idx = int(f)
				}
				st := tools[idx]
				if st == nil {
					st = &toolState{outIndex: nextIndex}
					nextIndex++
					tools[idx] = st
					toolOrder = append(toolOrder, idx)
				}
				if id, ok := tm["id"].(string); ok && id != "" {
					st.callID = id
				}
				var argsStr string
				if fn, ok := tm["function"].(map[string]any); ok {
					if name, ok := fn["name"].(string); ok && name != "" {
						st.name = name
					}
					if a, ok := fn["arguments"].(string); ok {
						argsStr = a
					}
				}
				if !st.added {
					st.added = true
					st.itemID = newBridgeItemID("fc")
					send("response.output_item.added", map[string]any{
						"output_index": st.outIndex,
						"item": map[string]any{"type": "function_call", "id": st.itemID, "status": "in_progress", "call_id": st.callID, "name": st.name, "arguments": ""},
					})
				}
				if argsStr != "" {
					st.args.WriteString(argsStr)
					send("response.function_call_arguments.delta", map[string]any{
						"item_id": st.itemID, "output_index": st.outIndex, "call_id": st.callID, "name": st.name, "delta": argsStr,
					})
				}
			}
		}
		return true
	}

	for scanner.Scan() {
		if !handleChunk(scanner.Text()) {
			break
		}
	}

	if upstreamFailure != "" {
		send("response.failed", map[string]any{
			"response": map[string]any{
				"id": responseID, "object": "response", "created_at": createdAt, "model": modelName,
				"status": "failed", "output": []any{},
				"error": map[string]any{"code": "upstream_error", "message": upstreamFailure},
			},
		})
		return []byte(rawTail.String()), upstreamFailure
	}

	output := make([]any, 0, 1+len(toolOrder))
	if messageStarted {
		full := textBuf.String()
		send("response.output_text.done", map[string]any{
			"item_id": messageItemID, "output_index": messageIndex, "content_index": 0, "text": full,
		})
		send("response.content_part.done", map[string]any{
			"item_id": messageItemID, "output_index": messageIndex, "content_index": 0,
			"part": map[string]any{"type": "output_text", "text": full, "annotations": []any{}, "logprobs": []any{}},
		})
		send("response.output_item.done", map[string]any{
			"output_index": messageIndex,
			"item": map[string]any{"type": "message", "id": messageItemID, "status": "completed", "role": "assistant",
				"content": []any{map[string]any{"type": "output_text", "text": full, "annotations": []any{}, "logprobs": []any{}}}},
		})
		output = append(output, map[string]any{
			"type": "message", "id": messageItemID, "status": "completed", "role": "assistant",
			"content": []any{map[string]any{"type": "output_text", "text": full, "annotations": []any{}, "logprobs": []any{}}},
		})
	}
	for _, idx := range toolOrder {
		st := tools[idx]
		args := st.args.String()
		send("response.function_call_arguments.done", map[string]any{
			"item_id": st.itemID, "output_index": st.outIndex, "call_id": st.callID, "name": st.name, "arguments": args,
		})
		send("response.output_item.done", map[string]any{
			"output_index": st.outIndex,
			"item": map[string]any{"type": "function_call", "id": st.itemID, "status": "completed", "call_id": st.callID, "name": st.name, "arguments": args},
		})
		output = append(output, map[string]any{
			"type": "function_call", "id": st.itemID, "status": "completed", "call_id": st.callID, "name": st.name, "arguments": args,
		})
	}

	prompt, completion, _, _ := parseTokenUsage([]byte(rawTail.String()))
	send("response.completed", map[string]any{
		"response": map[string]any{
			"id": responseID, "object": "response", "created_at": createdAt, "model": modelName,
			"status": "completed", "output": output,
			"usage": map[string]any{"input_tokens": prompt, "output_tokens": completion, "total_tokens": prompt + completion},
		},
	})
	return []byte(rawTail.String()), ""
}
