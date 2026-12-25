package app

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type aiTrialOutcome struct {
	Reply            string
	Model            string
	ModelRequested   string
	Status           string
	Degraded         bool
	DegradedReason   string
	LatencyMs        int
	PromptTokens     int
	CompletionTokens int
	TotalTokens      int
	ContentType      string
	RawBody          []byte
}

func approxTokens(messages []map[string]string, reply string) (int, int, int) {
	p := 0
	for _, m := range messages {
		p += utf8.RuneCountInString(m["content"]) / 4
	}
	if p < 1 {
		p = 1
	}
	c := utf8.RuneCountInString(reply) / 4
	if c < 1 && strings.TrimSpace(reply) != "" {
		c = 1
	}
	return p, c, p + c
}

func extractAIMessages(data map[string]any) ([]map[string]any, []map[string]string) {
	raw := data["messages"]
	outAny := []map[string]any{}
	outStr := []map[string]string{}
	if arr, ok := raw.([]any); ok {
		for _, item := range arr {
			if m, ok := item.(map[string]any); ok {
				role, _ := m["role"].(string)
				content, _ := m["content"].(string)
				outAny = append(outAny, map[string]any{"role": role, "content": content})
				outStr = append(outStr, map[string]string{"role": role, "content": content})
			}
		}
	}
	return outAny, outStr
}

func extractReply(data map[string]any) string {
	if s, ok := firstString(data, "reply", "content", "text", "answer"); ok {
		return s
	}
	if choices, ok := data["choices"].([]any); ok && len(choices) > 0 {
		if ch, ok := choices[0].(map[string]any); ok {
			if msg, ok := ch["message"].(map[string]any); ok {
				if s, ok := firstString(msg, "content", "text"); ok {
					return s
				}
			}
			if s, ok := firstString(ch, "text", "content"); ok {
				return s
			}
		}
	}
	return ""
}

func extractDegradedReason(data map[string]any) string {
	if s, ok := firstString(data, "degradedReason", "degraded_reason", "reason", "detail", "message", "error"); ok {
		return s
	}
	if e, ok := data["error"].(map[string]any); ok {
		if s, ok := firstString(e, "message", "detail", "code", "reason"); ok {
			return s
		}
	}
	if s, ok := firstString(data, "status"); ok && (s == "degraded" || s == "error") {
		return "AI 返回降级状态"
	}
	return ""
}

func aiMessagePayload(messages []map[string]string) []map[string]string {
	out := make([]map[string]string, 0, len(messages))
	for _, m := range messages {
		out = append(out, map[string]string{"role": m["role"], "content": m["content"]})
	}
	return out
}

func normalizeAIResult(res AIResult, requested string, fallbackModel string, messages []map[string]string) aiTrialOutcome {
	out := aiTrialOutcome{
		ModelRequested: requested,
		Model:          fallbackModel,
		LatencyMs:      res.LatencyMs,
	}
	if out.LatencyMs <= 0 {
		out.LatencyMs = 1
	}
	if res.Err != nil || res.HTTPStatus >= 400 || res.HTTPStatus == 0 {
		if res.HTTPStatus == 0 && res.Err == nil {
			return out
		}
		// 非 2xx 时优先解析降级原因
		reason := ""
		if len(res.Body) > 0 {
			if data, err := unwrapAIData(res.Body); err == nil {
				reason = extractDegradedReason(data)
				if model, ok := firstString(data, "model", "modelReturned", "model_returned"); ok {
					out.Model = model
				}
				p, c, t := aiUsageFrom(data)
				out.PromptTokens, out.CompletionTokens, out.TotalTokens = p, c, t
			}
		}
		if reason == "" {
			reason = aiErrorReason(res, nil)
		}
		out.Degraded = true
		out.Status = "degraded"
		out.DegradedReason = sanitizeExcerpt(reason, 300)
		out.Reply = ""
		return out
	}
	data, err := unwrapAIData(res.Body)
	if err != nil {
		out.Degraded = true
		out.Status = "degraded"
		out.DegradedReason = aiErrorReason(res, err)
		return out
	}
	if model, ok := firstString(data, "model", "modelReturned", "model_returned"); ok {
		out.Model = model
	}
	reply := extractReply(data)
	degraded, _ := firstBool(data, "degraded")
	status, _ := firstString(data, "status")
	if status == "degraded" || status == "error" {
		degraded = true
	}
	reason := extractDegradedReason(data)
	if degraded || reply == "" {
		if reason == "" {
			if reply == "" {
				reason = "AI 未返回有效回复内容"
			} else {
				reason = "AI 返回降级状态"
			}
		}
		out.Degraded = true
		out.Status = "degraded"
		out.DegradedReason = sanitizeExcerpt(reason, 300)
		out.Reply = ""
		if latency := int(firstNumber(data, "latencyMs", "latency_ms")); latency > 0 {
			out.LatencyMs = latency
		}
		p, c, t := aiUsageFrom(data)
		out.PromptTokens, out.CompletionTokens, out.TotalTokens = p, c, t
		return out
	}
	out.Status = "ok"
	out.Degraded = false
	out.Reply = reply
	if latency := int(firstNumber(data, "latencyMs", "latency_ms")); latency > 0 {
		out.LatencyMs = latency
	}
	p, c, t := aiUsageFrom(data)
	if t == 0 {
		p, c, t = approxTokens(messages, reply)
	}
	out.PromptTokens, out.CompletionTokens, out.TotalTokens = p, c, t
	return out
}

func (s *Server) callModelTrialAI(ctx context.Context, modelID string, messages []map[string]string, temperature float64, maxTokens int, stream bool, requestID string) (aiTrialOutcome, AIResult) {
	payload := map[string]any{
		"kind":            "model_trial",
		"model":           s.cfg.LLMModel,
		"modelRequested":  modelID,
		"model_requested": modelID,
		"modelId":         modelID,
		"messages":        aiMessagePayload(messages),
		"temperature":     temperature,
		"maxTokens":       maxTokens,
		"max_tokens":      maxTokens,
		"stream":          stream,
	}
	res := s.ai.post(ctx, "/moma-ai/api/v1/model-trial", payload, requestID)
	out := normalizeAIResult(res, modelID, s.cfg.LLMModel, messages)
	out.ContentType = res.ContentType
	out.RawBody = res.Body
	return out, res
}

type chatMessageInput struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type modelTrialReq struct {
	Messages    []chatMessageInput `json:"messages"`
	Temperature *float64           `json:"temperature"`
	MaxTokens   *int               `json:"maxTokens"`
	Stream      bool               `json:"stream"`
}

func validateTrialReq(req modelTrialReq) ([]map[string]string, float64, int, []FieldError) {
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if len(req.Messages) == 0 {
		add("messages", "messages 不能为空")
	}
	if len(req.Messages) > 50 {
		add("messages", "单次对话消息数不能超过 50 条")
	}
	totalLen := 0
	out := make([]map[string]string, 0, len(req.Messages))
	for i, m := range req.Messages {
		role := strings.TrimSpace(m.Role)
		switch role {
		case "system", "user", "assistant":
		default:
			add(fmt.Sprintf("messages[%d].role", i), "角色须为 system/user/assistant")
		}
		content := m.Content
		if strings.TrimSpace(content) == "" {
			add(fmt.Sprintf("messages[%d].content", i), "消息内容不能为空")
		}
		totalLen += utf8.RuneCountInString(content)
		out = append(out, map[string]string{"role": role, "content": content})
	}
	if totalLen > 32000 {
		add("messages", "消息总长度不能超过 32000 字符")
	}
	temp := 0.7
	if req.Temperature != nil {
		temp = *req.Temperature
		if temp < 0 || temp > 2 {
			add("temperature", "temperature 须在 0-2 之间")
		}
	}
	maxTok := 512
	if req.MaxTokens != nil {
		maxTok = *req.MaxTokens
		if maxTok < 1 || maxTok > 4096 {
			add("maxTokens", "maxTokens 须在 1-4096 之间")
		}
	}
	return out, temp, maxTok, errs
}

func (s *Server) handleModelTrial(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if m.Status == "下线" {
		s.conflict(c, "模型已下线，不可在线试用")
		return
	}
	var req modelTrialReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	messages, temp, maxTok, errs := validateTrialReq(req)
	if len(errs) > 0 {
		s.bad(c, "在线试用参数校验失败", errs...)
		return
	}
	out, res := s.callModelTrialAI(c.Request.Context(), m.ID, messages, temp, maxTok, req.Stream, requestID(c))
	bd := s.boundary()
	bd.Model = out.Model
	now := time.Now().UTC()
	run := AIRun{
		ID:               newID("airun"),
		Kind:             "model_trial",
		RequestID:        requestID(c),
		ModelRequested:   m.ID,
		ModelReturned:    out.Model,
		InputExcerpt:     sanitizeExcerpt(joinMessages(messages), 500),
		OutputExcerpt:    sanitizeExcerpt(out.Reply, 500),
		Candidates:       rawJSON([]any{}),
		LatencyMs:        out.LatencyMs,
		PromptTokens:     out.PromptTokens,
		CompletionTokens: out.CompletionTokens,
		TotalTokens:      out.TotalTokens,
		Status:           out.Status,
		Degraded:         out.Degraded,
		DegradedReason:   out.DegradedReason,
		NeedsReview:      true,
		Boundary:         rawJSON(bd),
		ActorRole:        c.GetString("role"),
		CreatedAt:        now,
	}
	if err := s.db.Create(&run).Error; err != nil {
		apiErr(c, err)
		return
	}
	auditResult := "通过"
	if out.Degraded {
		auditResult = "失败"
	}
	s.audit(c, "模型在线试用", "调用真实模型试用", fmt.Sprintf("模型 %s 在线试用，实际模型 %s，状态 %s", m.ID, out.Model, out.Status), auditResult, false)
	if req.Stream && strings.Contains(strings.ToLower(res.ContentType), "text/event-stream") && len(res.Body) > 0 {
		c.Data(http.StatusOK, "text/event-stream; charset=utf-8", res.Body)
		return
	}
	respMessages := append([]map[string]string{}, messages...)
	if out.Reply != "" {
		respMessages = append(respMessages, map[string]string{"role": "assistant", "content": out.Reply})
	}
	usage := gin.H{
		"promptTokens":     out.PromptTokens,
		"completionTokens": out.CompletionTokens,
		"totalTokens":      out.TotalTokens,
	}
	degradedReason := any(nil)
	if out.DegradedReason != "" {
		degradedReason = out.DegradedReason
	}
	s.ok(c, gin.H{
		"reply":          out.Reply,
		"modelRequested": m.ID,
		"model":          out.Model,
		"latencyMs":      out.LatencyMs,
		"usage":          usage,
		"status":         out.Status,
		"degraded":       out.Degraded,
		"degradedReason": degradedReason,
		"needsReview":    true,
		"boundary":       bd,
		"aiRunId":        run.ID,
		"messages":       respMessages,
	})
}

func joinMessages(messages []map[string]string) string {
	parts := make([]string, 0, len(messages))
	for _, m := range messages {
		parts = append(parts, m["role"]+": "+m["content"])
	}
	return strings.Join(parts, "\n")
}

// ---------- Probe ----------

type modelProbeReq struct {
	Messages    []chatMessageInput `json:"messages"`
	Temperature *float64           `json:"temperature"`
	MaxTokens   *int               `json:"maxTokens"`
	Window      string             `json:"window"`
	Stream      bool               `json:"stream"`
}

func (s *Server) handleModelProbe(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if m.Status == "下线" {
		s.conflict(c, "模型已下线，不可探测")
		return
	}
	var req modelProbeReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	messages := make([]map[string]string, 0, len(req.Messages))
	totalLen := 0
	errs := []FieldError{}
	for i, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		if role != "system" && role != "user" && role != "assistant" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("messages[%d].role", i), Message: "角色须为 system/user/assistant"})
		}
		if strings.TrimSpace(msg.Content) == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("messages[%d].content", i), Message: "消息内容不能为空"})
		}
		totalLen += utf8.RuneCountInString(msg.Content)
		messages = append(messages, map[string]string{"role": role, "content": msg.Content})
	}
	if totalLen > 4000 {
		errs = append(errs, FieldError{Field: "messages", Message: "探测消息长度不能超过 4000 字符"})
	}
	if len(messages) == 0 {
		messages = []map[string]string{{"role": "user", "content": "ping"}}
	}
	temp := 0.0
	if req.Temperature != nil {
		temp = *req.Temperature
		if temp < 0 || temp > 2 {
			errs = append(errs, FieldError{Field: "temperature", Message: "temperature 须在 0-2 之间"})
		}
	}
	maxTok := 16
	if req.MaxTokens != nil {
		maxTok = *req.MaxTokens
		if maxTok < 1 || maxTok > 4096 {
			errs = append(errs, FieldError{Field: "maxTokens", Message: "maxTokens 须在 1-4096 之间"})
		}
	}
	if len(errs) > 0 {
		s.bad(c, "模型探测参数校验失败", errs...)
		return
	}
	window := strings.TrimSpace(req.Window)
	if window == "" {
		window = "30s"
	}
	if window != "30s" && window != "1h" && window != "1d" {
		s.bad(c, "window 仅支持 30s、1h、1d", FieldError{Field: "window", Message: "窗口取值不合法"})
		return
	}
	payload := map[string]any{
		"kind":            "model_probe",
		"model":           s.cfg.LLMModel,
		"modelRequested":  m.ID,
		"model_requested": m.ID,
		"modelId":         m.ID,
		"messages":        aiMessagePayload(messages),
		"temperature":     temp,
		"maxTokens":       maxTok,
		"max_tokens":      maxTok,
		"stream":          false,
	}
	res := s.ai.post(c.Request.Context(), "/moma-ai/api/v1/model-probe", payload, requestID(c))
	now := time.Now().UTC()
	latency := res.LatencyMs
	if latency <= 0 {
		latency = 1
	}
	actualModel := s.cfg.LLMModel
	available := false
	degraded := false
	status := "不可用"
	errMsg := ""
	ttft := 0
	e2e := latency
	tps := 0.0
	availability := 0.0
	pTokens, cTokens, tTokens := 0, 0, 0
	reply := ""
	if res.Err != nil || res.HTTPStatus >= 400 || res.HTTPStatus == 0 {
		degraded = true
		status = "不可用"
		errMsg = aiErrorReason(res, nil)
		if res.Err == nil && res.HTTPStatus == 0 {
			errMsg = "AI 服务未返回响应"
		}
		if len(res.Body) > 0 {
			if data, err := unwrapAIData(res.Body); err == nil {
				if reason := extractDegradedReason(data); reason != "" {
					errMsg = sanitizeExcerpt(reason, 300)
				}
				if mm, ok := firstString(data, "model", "modelReturned", "model_returned"); ok {
					actualModel = mm
				}
				p, c, t := aiUsageFrom(data)
				pTokens, cTokens, tTokens = p, c, t
			}
		}
	} else if data, err := unwrapAIData(res.Body); err != nil {
		degraded = true
		status = "不可用"
		errMsg = aiErrorReason(res, err)
	} else {
		if mm, ok := firstString(data, "model", "modelReturned", "model_returned"); ok {
			actualModel = mm
		}
		reply = extractReply(data)
		d, _ := firstBool(data, "degraded")
		st, _ := firstString(data, "status")
		reason := extractDegradedReason(data)
		availField, hasAvail := firstBool(data, "available")
		bad := d || st == "degraded" || st == "error" || (hasAvail && !availField)
		if !bad && !hasAvail && reply == "" && st != "ok" && st != "正常" {
			bad = true
		}
		if bad {
			degraded = true
			status = "不可用"
			errMsg = reason
			if errMsg == "" {
				errMsg = "AI 探测未返回有效结果"
			}
		} else {
			available = true
			status = "正常"
			if hasAvail {
				available = availField
				if !available {
					status = "不可用"
				}
			}
			if !available {
				degraded = true
				if errMsg == "" {
					errMsg = reason
				}
				if errMsg == "" {
					errMsg = "探测结果标记为不可用"
				}
			}
		}
		if l := int(firstNumber(data, "latencyMs", "latency_ms", "e2eMs", "e2e_ms")); l > 0 {
			latency = l
			e2e = l
		}
		if v := int(firstNumber(data, "ttftMs", "ttft_ms")); v > 0 {
			ttft = v
		}
		if v := firstNumber(data, "tps"); v > 0 {
			tps = v
		}
		if v := firstNumber(data, "availability"); v > 0 {
			availability = v
		}
		p, c, t := aiUsageFrom(data)
		if t == 0 && available {
			p, c, t = approxTokens(messages, reply)
		}
		pTokens, cTokens, tTokens = p, c, t
		if available && tps == 0 && cTokens > 0 && latency > 0 {
			tps = float64(cTokens) / (float64(latency) / 1000.0)
		}
		if available && availability == 0 {
			availability = 100
		}
	}
	if ttft <= 0 {
		ttft = latency
	}
	if e2e <= 0 {
		e2e = latency
	}
	if available {
		degraded = false
		status = "正常"
		errMsg = ""
	} else if degraded == false {
		degraded = true
	}
	probe := Probe{
		ID:               newID("probe"),
		ModelID:          m.ID,
		Dimension:        rawJSON([]string{"能力", "效能", "难易"}),
		FrequencySec:     10,
		Window:           window,
		TTFTMs:           ttft,
		E2EMs:            e2e,
		TPS:              tps,
		Availability:     availability,
		Source:           "active",
		Status:           status,
		Error:            sanitizeExcerpt(errMsg, 300),
		ModelReturned:    actualModel,
		PromptTokens:     pTokens,
		CompletionTokens: cTokens,
		TotalTokens:      tTokens,
		ProbedAt:         now,
		CreatedAt:        now,
	}
	if err := s.db.Create(&probe).Error; err != nil {
		apiErr(c, err)
		return
	}
	bd := s.boundary()
	bd.Model = actualModel
	runStatus := "ok"
	if !available || degraded {
		runStatus = "degraded"
	}
	run := AIRun{
		ID:               newID("airun"),
		Kind:             "model_probe",
		RequestID:        requestID(c),
		ModelRequested:   m.ID,
		ModelReturned:    actualModel,
		InputExcerpt:     sanitizeExcerpt(joinMessages(messages), 500),
		OutputExcerpt:    sanitizeExcerpt(firstNonEmpty(reply, errMsg), 500),
		Candidates:       rawJSON([]any{}),
		LatencyMs:        latency,
		PromptTokens:     pTokens,
		CompletionTokens: cTokens,
		TotalTokens:      tTokens,
		Status:           runStatus,
		Degraded:         degraded || !available,
		DegradedReason:   sanitizeExcerpt(errMsg, 300),
		NeedsReview:      true,
		Boundary:         rawJSON(bd),
		ActorRole:        c.GetString("role"),
		CreatedAt:        now,
	}
	if err := s.db.Create(&run).Error; err != nil {
		apiErr(c, err)
		return
	}
	auditResult := "通过"
	if !available {
		auditResult = "失败"
	}
	s.audit(c, "模型探测", "真实模型探测", fmt.Sprintf("模型 %s 探测状态 %s，来源 active", m.ID, status), auditResult, false)
	errVal := any(nil)
	if errMsg != "" {
		errVal = sanitizeExcerpt(errMsg, 300)
	}
	s.ok(c, gin.H{
		"id":               probe.ID,
		"modelId":          m.ID,
		"modelRequested":   m.ID,
		"model":            actualModel,
		"ttftMs":           ttft,
		"e2eMs":            e2e,
		"latencyMs":        latency,
		"tps":              tps,
		"availability":     availability,
		"available":        available,
		"status":           status,
		"source":           "active",
		"promptTokens":     pTokens,
		"completionTokens": cTokens,
		"totalTokens":      tTokens,
		"probedAt":         now.Format(time.RFC3339),
		"error":            errVal,
		"needsReview":      true,
		"degraded":         degraded || !available,
		"boundary":         bd,
		"aiRunId":          run.ID,
	})
}

// ---------- Intent route preview ----------

type ruleCandidate struct {
	ModelID string  `json:"modelId"`
	Score   float64 `json:"score"`
	Reason  string  `json:"reason"`
}

var priceNumberPattern = regexp.MustCompile(`[0-9]+(?:\.[0-9]+)?`)

func priceValue(price string) float64 {
	m := priceNumberPattern.FindString(price)
	if m == "" {
		return 0
	}
	f, err := strconv.ParseFloat(m, 64)
	if err != nil {
		return 0
	}
	return f
}

func l1TypeFromCapability(capability string) string {
	lower := strings.ToLower(capability)
	if strings.Contains(capability, "智能体") || strings.Contains(lower, "agent") {
		return "agent"
	}
	if strings.Contains(capability, "工具") || strings.Contains(lower, "tool") {
		return "tool"
	}
	return "model"
}

var intentKeywords = map[string][]string{
	"agri_qa":     {"农业", "种植", "农技", "施肥", "追肥", "水稻", "小麦", "玉米", "病害", "防治", "黄斑", "问答", "技术", "政策"},
	"pest_vision": {"图片", "图像", "照片", "识别", "虫情", "虫害", "诊断", "视觉"},
	"data_calc":   {"土壤", "墒情", "气象", "时序", "统计", "预测", "数据", "分析"},
	"content_gen": {"图文", "素材", "视频", "生成", "培训", "科普"},
}

func selectRuleIntent(input string, intents []Intent) (Intent, float64, bool) {
	bestIdx := -1
	bestScore := 0
	for i, in := range intents {
		if !in.Enabled {
			continue
		}
		score := 0
		if in.Name != "" && strings.Contains(input, in.Name) {
			score += 3
		}
		if in.Code != "" && strings.Contains(strings.ToLower(input), strings.ToLower(in.Code)) {
			score += 4
		}
		for _, kw := range intentKeywords[in.Code] {
			if strings.Contains(input, kw) {
				score++
			}
		}
		runes := []rune(in.Name)
		for i := 0; i+2 <= len(runes); i++ {
			part := string(runes[i : i+2])
			if part != "" && strings.Contains(input, part) {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestIdx = i
		}
	}
	if bestIdx < 0 {
		for i, in := range intents {
			if in.Enabled {
				bestIdx = i
				break
			}
		}
	}
	if bestIdx < 0 {
		return Intent{Code: "general", Name: "通用请求", TargetCapability: "模型 · 农业大模型", BackupCapability: "模型 · 作物长势分析 13B"}, 0.5, false
	}
	conf := 0.5
	if bestScore > 0 {
		conf = 0.55 + 0.06*float64(bestScore)
		if conf > 0.92 {
			conf = 0.92
		}
	}
	return intents[bestIdx], conf, bestScore > 0
}

func (s *Server) buildRuleCandidates(pref RoutePreference, requested []string, input string) []ruleCandidate {
	var models []Model
	_ = s.db.Where("status IN ?", []string{"公开上线", "即将下线"}).Find(&models).Error
	if len(models) == 0 {
		return []ruleCandidate{}
	}
	var suppliers []Supplier
	_ = s.db.Find(&suppliers).Error
	supMap := map[string]Supplier{}
	for _, sp := range suppliers {
		supMap[sp.ID] = sp
	}
	allowed := map[string]bool{}
	for _, id := range requested {
		if strings.TrimSpace(id) != "" {
			allowed[id] = true
		}
	}
	white := map[string]bool{}
	for _, id := range jsonStrings(pref.Whitelist) {
		white[id] = true
	}
	black := map[string]bool{}
	for _, id := range jsonStrings(pref.Blacklist) {
		black[id] = true
	}
	filtered := make([]Model, 0, len(models))
	maxTTFT := 0
	maxTPS := 0.0
	for _, m := range models {
		if len(allowed) > 0 && !allowed[m.ID] {
			continue
		}
		sp, ok := supMap[m.SupplierID]
		if !ok || sp.Status != "启用" {
			continue
		}
		if pref.ZDROnly && !m.ZDR {
			continue
		}
		switch pref.WhitelistMode {
		case "white", "force_white":
			if len(white) > 0 && !white[m.SupplierID] {
				continue
			}
			if pref.WhitelistMode == "force_white" && len(white) == 0 {
				continue
			}
		case "black":
			if black[m.SupplierID] {
				continue
			}
		}
		filtered = append(filtered, m)
		if m.TTFTMs > maxTTFT {
			maxTTFT = m.TTFTMs
		}
		if m.TPS > maxTPS {
			maxTPS = m.TPS
		}
	}
	results := make([]ruleCandidate, 0, len(filtered))
	for _, m := range filtered {
		latFactor := 1.0
		if maxTTFT > 0 {
			latFactor = 1.0 - float64(m.TTFTMs)/float64(maxTTFT)
			if latFactor < 0 {
				latFactor = 0
			}
		}
		tpsFactor := 0.5
		if maxTPS > 0 {
			tpsFactor = m.TPS / maxTPS
		}
		price := priceValue(m.Price)
		priceFactor := 1.0 / (1.0 + price*100)
		var score float64
		switch pref.Strategy {
		case "成本优先":
			score = float64(m.Score)*0.4 + priceFactor*60
		case "效果优先":
			score = float64(m.Score)
		default:
			score = float64(m.Score)*0.65 + latFactor*35
		}
		switch pref.ProviderSort {
		case "延迟优先":
			score += latFactor * 4
		case "价格优先":
			score += priceFactor * 4
		case "吞吐优先":
			score += tpsFactor * 4
		case "平衡":
			score += (latFactor + tpsFactor + priceFactor) / 3 * 4
		}
		if score > 100 {
			score = 100
		}
		reason := fmt.Sprintf("综合评分 %d，TTFT %dms，TPS %.0f，%s；满足路由硬约束", m.Score, m.TTFTMs, m.TPS, pref.Strategy)
		results = append(results, ruleCandidate{ModelID: m.ID, Score: round2(score), Reason: reason})
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].Score == results[j].Score {
			return results[i].ModelID < results[j].ModelID
		}
		return results[i].Score > results[j].Score
	})
	if len(results) > 5 {
		results = results[:5]
	}
	return results
}

type routePreviewReq struct {
	Input        string   `json:"input"`
	PreferenceID string   `json:"preferenceId"`
	Candidates   []string `json:"candidates"`
}

func validCandidateList(cands []map[string]any) []map[string]any {
	out := make([]map[string]any, 0, len(cands))
	for _, c := range cands {
		id, _ := firstString(c, "modelId", "model_id", "id")
		if id == "" {
			continue
		}
		item := map[string]any{
			"modelId": id,
			"score":   firstNumber(c, "score", "confidence"),
			"reason":  stringVal(firstStringFallback(c, "reason", "rationale")),
		}
		out = append(out, item)
	}
	return out
}

func stringVal(s string, _ bool) string { return s }

func firstStringFallback(m map[string]any, keys ...string) (string, bool) {
	return firstString(m, keys...)
}

func (s *Server) handleRoutePreview(c *gin.Context) {
	var req routePreviewReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	input := strings.TrimSpace(req.Input)
	if input == "" {
		s.bad(c, "请输入要预演的请求内容", FieldError{Field: "input", Message: "input 不能为空"})
		return
	}
	if utf8.RuneCountInString(input) > 4000 {
		s.bad(c, "请求内容不能超过 4000 字符", FieldError{Field: "input", Message: "内容过长"})
		return
	}
	pref, err := s.loadDefaultRoutePreference()
	if err != nil {
		apiErr(c, err)
		return
	}
	var intents []Intent
	_ = s.db.Order("code asc").Find(&intents).Error
	ruleIntent, ruleConf, ruleHit := selectRuleIntent(input, intents)
	ruleCandidates := s.buildRuleCandidates(pref, req.Candidates, input)
	ruleL1 := l1TypeFromCapability(ruleIntent.TargetCapability)
	topModel := ""
	if len(ruleCandidates) > 0 {
		topModel = ruleCandidates[0].ModelID
	}
	ruleReason := fmt.Sprintf("规则命中意图 %s（%s），候选模型 %d 个，策略 %s", ruleIntent.Code, ruleIntent.Name, len(ruleCandidates), pref.Strategy)
	if !ruleHit {
		ruleReason = fmt.Sprintf("规则未命中明确关键词，按兜底意图 %s 与策略 %s 生成候选", ruleIntent.Code, pref.Strategy)
	}
	if len(ruleCandidates) == 0 {
		reason := "无可用候选模型：请检查模型状态、供应商启停、ZDR 与白名单/黑名单硬约束"
		now := time.Now().UTC()
		bd := s.boundary()
		run := AIRun{
			ID: newID("airun"), Kind: "intent_route", RequestID: requestID(c), ModelRequested: "auto",
			ModelReturned: s.cfg.LLMModel, InputExcerpt: sanitizeExcerpt(input, 500),
			OutputExcerpt: reason, Intent: &ruleIntent.Code, Confidence: &ruleConf, L1Type: &ruleL1,
			Candidates: rawJSON([]any{}), Reason: &reason, LatencyMs: 1, Status: "degraded",
			Degraded: true, DegradedReason: reason, NeedsReview: true, Boundary: rawJSON(bd),
			ActorRole: c.GetString("role"), CreatedAt: now,
		}
		_ = s.db.Create(&run).Error
		recommended := ""
		s.audit(c, "路由预演", "意图识别与路由预演", "无可用候选模型，规则返回明确原因", "失败", false)
		s.ok(c, gin.H{
			"requestId": requestID(c), "ruleCandidates": []ruleCandidate{},
			"intent": ruleIntent.Code, "intentName": ruleIntent.Name, "confidence": ruleConf,
			"l1Type": ruleL1, "targetCapability": ruleIntent.TargetCapability,
			"backupCapability": ruleIntent.BackupCapability, "recommendedModel": recommended,
			"candidates": []any{}, "reason": reason, "latencyMs": 1,
			"usage":  gin.H{"promptTokens": 0, "completionTokens": 0, "totalTokens": 0},
			"status": "degraded", "degraded": true, "degradedReason": reason,
			"needsReview": true, "model": s.cfg.LLMModel, "boundary": bd, "aiRunId": run.ID,
		})
		return
	}
	prefPayload := routePrefResponse(pref)
	payload := map[string]any{
		"input":           input,
		"query":           input,
		"ruleCandidates":  ruleCandidates,
		"rule_candidates": ruleCandidates,
		"candidates":      ruleCandidates,
		"preference":      prefPayload,
		"routePref":       prefPayload,
		"route_pref":      prefPayload,
		"intents":         intentsPayload(intents),
		"model":           s.cfg.LLMModel,
	}
	res := s.ai.post(c.Request.Context(), "/moma-ai/api/v1/intent-route", payload, requestID(c))
	now := time.Now().UTC()
	latency := res.LatencyMs
	if latency <= 0 {
		latency = 1
	}
	actualModel := s.cfg.LLMModel
	status := "ok"
	degraded := false
	degradedReason := ""
	intentCode := ruleIntent.Code
	intentName := ruleIntent.Name
	confidence := ruleConf
	l1 := ruleL1
	targetCap := ruleIntent.TargetCapability
	backupCap := ruleIntent.BackupCapability
	recommended := topModel
	candidates := make([]map[string]any, 0, len(ruleCandidates))
	for _, rc := range ruleCandidates {
		candidates = append(candidates, map[string]any{"modelId": rc.ModelID, "score": rc.Score, "reason": rc.Reason})
	}
	reason := ruleReason
	pTokens, cTokens, tTokens := 0, 0, 0

	applyFallback := func(why string) {
		degraded = true
		status = "degraded"
		degradedReason = sanitizeExcerpt(why, 300)
		intentCode = ruleIntent.Code
		intentName = ruleIntent.Name
		confidence = ruleConf
		l1 = ruleL1
		targetCap = ruleIntent.TargetCapability
		backupCap = ruleIntent.BackupCapability
		recommended = topModel
		candidates = make([]map[string]any, 0, len(ruleCandidates))
		for _, rc := range ruleCandidates {
			candidates = append(candidates, map[string]any{"modelId": rc.ModelID, "score": rc.Score, "reason": rc.Reason})
		}
		reason = ruleReason + "；AI 降级：" + degradedReason
	}

	if res.Err != nil || res.HTTPStatus >= 400 || res.HTTPStatus == 0 {
		applyFallback(aiErrorReason(res, nil))
	} else if data, err := unwrapAIData(res.Body); err != nil {
		applyFallback(aiErrorReason(res, err))
	} else {
		if m, ok := firstString(data, "model", "modelReturned", "model_returned"); ok {
			actualModel = m
		}
		if l := int(firstNumber(data, "latencyMs", "latency_ms")); l > 0 {
			latency = l
		}
		p, c, t := aiUsageFrom(data)
		pTokens, cTokens, tTokens = p, c, t
		d, _ := firstBool(data, "degraded")
		st, _ := firstString(data, "status")
		aiReason := extractDegradedReason(data)
		if d || st == "degraded" || st == "error" {
			applyFallback(firstNonEmpty(aiReason, "AI 返回降级状态"))
		} else {
			validErr := ""
			override := false
			// 支持 intent 为对象形式
			if im, ok := data["intent"].(map[string]any); ok {
				if s, ok := firstString(im, "code", "intent", "name"); ok {
					intentCode = s
				}
				if s, ok := firstString(im, "name"); ok {
					intentName = s
				}
				if v := firstNumber(im, "confidence"); v > 0 {
					confidence = v
				}
				if s, ok := firstString(im, "l1Type", "l1_type", "l1"); ok {
					l1 = s
				}
			} else if s, ok := firstString(data, "intent", "intentCode", "intent_code"); ok {
				intentCode = s
			}
			if s, ok := firstString(data, "intentName", "intent_name"); ok {
				intentName = s
			}
			conf := firstNumber(data, "confidence")
			if conf > 0 {
				if conf > 1 && conf <= 100 {
					conf = conf / 100
				}
				if conf < 0 || conf > 1 {
					validErr = "AI 置信度越界"
				} else {
					confidence = conf
				}
			}
			if s, ok := firstString(data, "l1Type", "l1_type", "l1"); ok {
				l1 = strings.ToLower(strings.TrimSpace(s))
			}
			if l1 != "agent" && l1 != "model" && l1 != "tool" {
				validErr = "AI 一级能力类型不合法"
			}
			if s, ok := firstString(data, "targetCapability", "target_capability"); ok {
				targetCap = s
			}
			if s, ok := firstString(data, "backupCapability", "backup_capability"); ok {
				backupCap = s
			}
			candRaw := data["candidates"]
			aiCands := parseCandidatesAny(candRaw)
			normalized := validCandidateList(aiCands)
			if len(normalized) == 0 {
				validErr = "AI 候选评分缺失"
			}
			ruleSet := map[string]bool{}
			for _, rc := range ruleCandidates {
				ruleSet[rc.ModelID] = true
			}
			if len(normalized) > 0 {
				candidates = normalized
			}
			rec, recOK := firstString(data, "recommendedModel", "recommended_model", "recommended")
			if rec == "" || !recOK {
				validErr = "AI 缺少推荐模型"
			}
			if rec != "" {
				recValid := false
				for _, c := range candidates {
					if id, _ := c["modelId"].(string); id == rec {
						recValid = true
						break
					}
				}
				if !recValid || !ruleSet[rec] {
					override = true
				}
				recommended = rec
			}
			aiWhy, whyOK := firstString(data, "reason", "rationale", "explanation")
			if aiWhy == "" || !whyOK {
				validErr = "AI 缺少路由依据"
			} else {
				reason = aiWhy
			}
			if strings.TrimSpace(intentCode) == "" {
				validErr = "AI 意图缺失"
			}
			if validErr != "" {
				applyFallback(validErr)
			} else if override {
				applyFallback("AI 推荐模型不在规则候选集内，已回退规则候选")
			} else {
				status = "ok"
				degraded = false
				degradedReason = ""
			}
		}
	}
	if len(candidates) == 0 {
		for _, rc := range ruleCandidates {
			candidates = append(candidates, map[string]any{"modelId": rc.ModelID, "score": rc.Score, "reason": rc.Reason})
		}
	}
	bd := s.boundary()
	bd.Model = actualModel
	run := AIRun{
		ID:               newID("airun"),
		Kind:             "intent_route",
		RequestID:        requestID(c),
		ModelRequested:   "auto",
		ModelReturned:    actualModel,
		InputExcerpt:     sanitizeExcerpt(input, 500),
		OutputExcerpt:    sanitizeExcerpt(reason, 500),
		Intent:           &intentCode,
		Confidence:       &confidence,
		L1Type:           &l1,
		RecommendedModel: &recommended,
		Candidates:       rawJSON(candidates),
		Reason:           &reason,
		LatencyMs:        latency,
		PromptTokens:     pTokens,
		CompletionTokens: cTokens,
		TotalTokens:      tTokens,
		Status:           status,
		Degraded:         degraded,
		DegradedReason:   degradedReason,
		NeedsReview:      true,
		Boundary:         rawJSON(bd),
		ActorRole:        c.GetString("role"),
		CreatedAt:        now,
	}
	if err := s.db.Create(&run).Error; err != nil {
		apiErr(c, err)
		return
	}
	auditResult := "通过"
	if degraded {
		auditResult = "失败"
	}
	s.audit(c, "路由预演", "意图识别与路由预演", fmt.Sprintf("意图 %s，推荐模型 %s，状态 %s", intentCode, recommended, status), auditResult, false)
	degradedReasonVal := any(nil)
	if degradedReason != "" {
		degradedReasonVal = degradedReason
	}
	s.ok(c, gin.H{
		"requestId":        requestID(c),
		"ruleCandidates":   ruleCandidates,
		"intent":           intentCode,
		"intentName":       intentName,
		"confidence":       confidence,
		"l1Type":           l1,
		"targetCapability": targetCap,
		"backupCapability": backupCap,
		"recommendedModel": recommended,
		"candidates":       candidates,
		"reason":           reason,
		"latencyMs":        latency,
		"usage":            gin.H{"promptTokens": pTokens, "completionTokens": cTokens, "totalTokens": tTokens},
		"status":           status,
		"degraded":         degraded,
		"degradedReason":   degradedReasonVal,
		"needsReview":      true,
		"model":            actualModel,
		"boundary":         bd,
		"aiRunId":          run.ID,
	})
}

func intentsPayload(intents []Intent) []map[string]any {
	out := make([]map[string]any, 0, len(intents))
	for _, in := range intents {
		if !in.Enabled {
			continue
		}
		out = append(out, map[string]any{
			"code": in.Code, "name": in.Name, "description": in.Description,
			"targetCapability": in.TargetCapability, "backupCapability": in.BackupCapability,
		})
	}
	return out
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
}

func _unusedJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

var _ = gorm.ErrRecordNotFound
