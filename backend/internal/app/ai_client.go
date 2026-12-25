package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type AIClient struct {
	baseURL string
	timeout time.Duration
	client  *http.Client
}

type AIResult struct {
	HTTPStatus  int
	ContentType string
	Body        []byte
	LatencyMs   int
	Err         error
}

func newAIClient(cfg Config) *AIClient {
	timeout := cfg.AITimeout
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	return &AIClient{
		baseURL: strings.TrimRight(cfg.AIBaseURL, "/"),
		timeout: timeout,
		client:  &http.Client{Timeout: timeout},
	}
}

func (a *AIClient) post(ctx context.Context, path string, payload map[string]any, requestID string) AIResult {
	start := time.Now()
	bodyBytes, err := json.Marshal(payload)
	if err != nil {
		return AIResult{LatencyMs: 1, Err: err}
	}
	reqCtx, cancel := context.WithTimeout(ctx, a.timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, a.baseURL+path, bytes.NewReader(bodyBytes))
	if err != nil {
		return AIResult{LatencyMs: 1, Err: err}
	}
	req.Header.Set("Content-Type", "application/json")
	if requestID != "" {
		req.Header.Set("X-Request-Id", requestID)
	}
	resp, err := a.client.Do(req)
	if err != nil {
		return AIResult{LatencyMs: elapsedMs(start), Err: err}
	}
	defer resp.Body.Close()
	data, readErr := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	lat := elapsedMs(start)
	if readErr != nil {
		return AIResult{HTTPStatus: resp.StatusCode, ContentType: resp.Header.Get("Content-Type"), LatencyMs: lat, Err: readErr}
	}
	return AIResult{
		HTTPStatus:  resp.StatusCode,
		ContentType: resp.Header.Get("Content-Type"),
		Body:        data,
		LatencyMs:   lat,
	}
}

func elapsedMs(start time.Time) int {
	ms := int(time.Since(start).Milliseconds())
	if ms < 1 {
		return 1
	}
	return ms
}

func (a *AIClient) health(ctx context.Context) (configured bool, model string, status string, err error) {
	shortClient := &http.Client{Timeout: 2500 * time.Millisecond}
	for _, path := range []string{"/health", "/moma-ai/api/v1/health"} {
		req, reqErr := http.NewRequestWithContext(ctx, http.MethodGet, a.baseURL+path, nil)
		if reqErr != nil {
			err = reqErr
			continue
		}
		resp, doErr := shortClient.Do(req)
		if doErr != nil {
			err = doErr
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusNotFound {
			continue
		}
		if resp.StatusCode >= 400 {
			err = fmt.Errorf("AI 健康检查返回 HTTP %d", resp.StatusCode)
			return false, "", "error", err
		}
		var raw map[string]any
		if json.Unmarshal(body, &raw) == nil {
			if d, ok := raw["data"].(map[string]any); ok && len(d) > 0 {
				merged := map[string]any{}
				for k, v := range raw {
					merged[k] = v
				}
				for k, v := range d {
					merged[k] = v
				}
				raw = merged
			}
			if v, ok := findNested(raw, "configured", "keyConfigured", "key_configured", "apiKeyConfigured", "api_key_configured", "llmConfigured", "llm_configured", "hasKey", "has_key"); ok {
				if b, ok := v.(bool); ok {
					configured = b
				}
			} else if degraded, found := findNested(raw, "degraded"); found {
				if b, ok := degraded.(bool); ok && b {
					configured = false
				}
			}
			if s, ok := firstString(raw, "model", "llmModel", "llm_model", "modelName"); ok {
				model = s
			}
			if s, ok := firstString(raw, "status", "state"); ok {
				status = s
			}
			if _, found := findNested(raw, "configured", "keyConfigured", "key_configured", "apiKeyConfigured", "api_key_configured", "llmConfigured", "llm_configured", "hasKey", "has_key"); !found {
				if status == "ok" && !configured {
					if b, ok := findBool(raw, "degraded"); !ok || !b {
						configured = true
					}
				}
			}
			if status == "" {
				if configured {
					status = "ok"
				} else {
					status = "degraded"
				}
			}
			return configured, model, status, nil
		}
		return false, "", "error", fmt.Errorf("AI 健康检查响应无法解析")
	}
	if err == nil {
		err = fmt.Errorf("AI 服务不可达")
	}
	return false, "", "unavailable", err
}

func findNested(m map[string]any, keys ...string) (any, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			return v, true
		}
	}
	for _, v := range m {
		if child, ok := v.(map[string]any); ok {
			if got, found := findNested(child, keys...); found {
				return got, true
			}
		}
	}
	return nil, false
}

func findBool(m map[string]any, key string) (bool, bool) {
	if v, ok := m[key].(bool); ok {
		return v, true
	}
	for _, v := range m {
		if child, ok := v.(map[string]any); ok {
			if got, found := findBool(child, key); found {
				return got, found
			}
		}
	}
	return false, false
}

func firstString(m map[string]any, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				return s, true
			}
		}
	}
	return "", false
}

func unwrapAIData(body []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(body)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("AI 响应为空")
	}
	var raw any
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("AI 响应不是合法 JSON")
	}
	m, ok := raw.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("AI 响应不是 JSON 对象")
	}
	if d, ok := m["data"].(map[string]any); ok && len(d) > 0 {
		return d, nil
	}
	if r, ok := m["result"].(map[string]any); ok && len(r) > 0 {
		return r, nil
	}
	return m, nil
}

func aiErrorReason(res AIResult, parseErr error) string {
	if res.Err != nil {
		lower := strings.ToLower(res.Err.Error())
		if strings.Contains(lower, "timeout") || strings.Contains(lower, "deadline") {
			return "AI 服务调用超时，已降级保留规则结果"
		}
		return "AI 服务暂不可用：" + sanitizeExcerpt(res.Err.Error(), 120)
	}
	if res.HTTPStatus >= 400 {
		reason := ""
		if data, err := unwrapAIData(res.Body); err == nil {
			if s, ok := firstString(data, "degradedReason", "degraded_reason", "error", "message", "detail", "reason"); ok {
				reason = s
			}
		}
		if reason == "" {
			if data, err := unwrapAIData(res.Body); err == nil {
				if e, ok := data["error"].(map[string]any); ok {
					if s, ok := firstString(e, "message", "code"); ok {
						reason = s
					}
				}
			}
		}
		if reason == "" {
			reason = fmt.Sprintf("AI 服务返回 HTTP %d", res.HTTPStatus)
		}
		return sanitizeExcerpt(reason, 240)
	}
	if parseErr != nil {
		return "AI 响应解析失败：" + sanitizeExcerpt(parseErr.Error(), 120)
	}
	return "AI 调用未返回有效结果"
}

func aiUsageFrom(m map[string]any) (int, int, int) {
	p, c, t := 0, 0, 0
	if u, ok := m["usage"].(map[string]any); ok {
		p, c, t = usageNumbers(u)
	}
	if p == 0 && c == 0 && t == 0 {
		p, c, t = usageNumbers(m)
	}
	if t == 0 && (p > 0 || c > 0) {
		t = p + c
	}
	return p, c, t
}

func usageNumbers(m map[string]any) (int, int, int) {
	p := int(firstNumber(m, "promptTokens", "prompt_tokens", "inputTokens", "input_tokens"))
	c := int(firstNumber(m, "completionTokens", "completion_tokens", "outputTokens", "output_tokens"))
	t := int(firstNumber(m, "totalTokens", "total_tokens"))
	if t == 0 && (p > 0 || c > 0) {
		t = p + c
	}
	return p, c, t
}

func firstNumber(m map[string]any, keys ...string) float64 {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			switch n := v.(type) {
			case float64:
				return n
			case int:
				return float64(n)
			case int64:
				return float64(n)
			case json.Number:
				f, _ := n.Float64()
				return f
			}
		}
	}
	return 0
}

func firstBool(m map[string]any, keys ...string) (bool, bool) {
	for _, k := range keys {
		if v, ok := m[k]; ok {
			if b, ok := v.(bool); ok {
				return b, true
			}
		}
	}
	return false, false
}

func parseCandidatesAny(v any) []map[string]any {
	out := []map[string]any{}
	switch arr := v.(type) {
	case []any:
		for _, item := range arr {
			switch it := item.(type) {
			case map[string]any:
				cp := map[string]any{}
				for k, val := range it {
					cp[k] = val
				}
				out = append(out, cp)
			case string:
				out = append(out, map[string]any{"modelId": it, "score": 0, "reason": ""})
			}
		}
	case []map[string]any:
		out = append(out, arr...)
	}
	return out
}
