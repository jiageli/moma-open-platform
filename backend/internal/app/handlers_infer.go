package app

import (
	"crypto/subtle"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func validateBearerToken(c *gin.Context, s *Server) (*ApiKey, int, string, string) {
	raw := strings.TrimSpace(c.GetHeader("Authorization"))
	if raw == "" {
		return nil, http.StatusUnauthorized, "AUTH_REQUIRED", "缺少 Authorization: Bearer <动态令牌>"
	}
	parts := strings.SplitN(raw, " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "Authorization 头格式应为 Bearer <keyId>:<exp>:<nonce>:<signature>"
	}
	token := strings.TrimSpace(parts[1])
	segs := strings.Split(token, ":")
	if len(segs) != 4 {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "动态令牌格式无效"
	}
	keyID := segs[0]
	nonce := segs[2]
	exp, err := strconv.ParseInt(segs[1], 10, 64)
	if err != nil {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "动态令牌过期时间无效"
	}
	if time.Now().UTC().Unix() > exp {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "动态令牌已过期"
	}
	var key ApiKey
	if err := s.db.Where("id = ?", keyID).First(&key).Error; err != nil {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "调用密钥不存在"
	}
	if key.Status == "停用" {
		return nil, http.StatusForbidden, "FORBIDDEN", "调用密钥已停用，禁止调用"
	}
	if key.ExpiresAt != nil && key.ExpiresAt.Before(time.Now().UTC()) {
		return nil, http.StatusForbidden, "FORBIDDEN", "调用密钥已过期"
	}
	secret := decryptSecret(key.SecretEnc)
	if secret == "" {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "调用密钥未配置签名密钥"
	}
	expected := hmacHex(secret, keyID+"|"+segs[1]+"|"+nonce)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(segs[3])) != 1 {
		return nil, http.StatusUnauthorized, "UNAUTHENTICATED", "动态令牌签名无效"
	}
	return &key, 0, "", ""
}

func apiKeyScopeAllow(values []string, candidates ...string) bool {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		if v == "全部公开模型" || v == "全部可信供应商" || v == "all" {
			return true
		}
		for _, c := range candidates {
			if c != "" && v == c {
				return true
			}
		}
	}
	return false
}

func apiKeyAllowsModel(k ApiKey, m Model) bool {
	return apiKeyScopeAllow(jsonStrings(k.ScopeModels), m.ID, m.Name, m.Vendor)
}

func apiKeyAllowsSupplier(k ApiKey, sp Supplier) bool {
	return apiKeyScopeAllow(jsonStrings(k.ScopeSuppliers), sp.ID, sp.Name)
}

func (s *Server) apiKeyQuotaExceeded(k *ApiKey, estimatedTokens int, now time.Time) (bool, string, int) {
	if k == nil || k.LimitValue <= 0 {
		return false, "", 0
	}
	var start time.Time
	switch k.Period {
	case "day":
		start = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.UTC)
	case "month":
		start = time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, time.UTC)
	}
	q := s.db.Model(&CallLog{}).Where("key_id = ?", k.KeyPrefix)
	if !start.IsZero() {
		q = q.Where("occurred_at >= ?", start)
	}
	var agg struct {
		TotalTokens int64
		Calls       int64
		Credits     float64
	}
	_ = q.Select("COALESCE(SUM(total_tokens),0) AS total_tokens, COUNT(*) AS calls, COALESCE(SUM(credits),0) AS credits").Scan(&agg).Error
	used := int64(0)
	switch k.LimitType {
	case "token":
		used = agg.TotalTokens
		if used+int64(estimatedTokens) > k.LimitValue {
			return true, fmt.Sprintf("调用密钥 %s 的 Token 额度已用尽（周期 %s，上限 %d）", k.ID, k.Period, k.LimitValue), 60
		}
	case "calls":
		used = agg.Calls
		if used+1 > k.LimitValue {
			return true, fmt.Sprintf("调用密钥 %s 的调用次数额度已用尽（周期 %s，上限 %d）", k.ID, k.Period, k.LimitValue), 60
		}
	case "credits":
		used = int64(agg.Credits)
		if used+1 > k.LimitValue {
			return true, fmt.Sprintf("调用密钥 %s 的积分额度已用尽（周期 %s，上限 %d）", k.ID, k.Period, k.LimitValue), 60
		}
	}
	return false, "", 0
}

func (s *Server) usageLevelForRole(role string) string {
	switch role {
	case "platform_admin":
		return "L6"
	case "ops":
		return "L4"
	case "developer":
		return "L3"
	case "guest":
		return "L1"
	default:
		return "L1"
	}
}

func (s *Server) policyForLevel(level string) *RateLimitPolicy {
	var p RateLimitPolicy
	if err := s.db.Where("level = ? AND enabled = ?", level, true).Order("is_special desc, sort asc").First(&p).Error; err != nil {
		return nil
	}
	return &p
}

func estimatePromptTokens(messages []map[string]string) int {
	total := 0
	for _, m := range messages {
		total += utf8.RuneCountInString(m["content"])
	}
	n := total / 4
	if n < 1 {
		n = 1
	}
	return n
}

func (s *Server) recordRateLimitHit(target, dimension string, current, limit, retry int) {
	hit := RateLimitHit{
		ID: newID("hit"), OccurredAt: time.Now().UTC(), Target: target, Dimension: dimension,
		Current: current, Limit: limit, RetryAfterSec: retry,
	}
	_ = s.db.Create(&hit).Error
}

type chatReq struct {
	Model       string             `json:"model"`
	Messages    []chatMessageInput `json:"messages"`
	Temperature *float64           `json:"temperature"`
	MaxTokens   *int               `json:"maxTokens"`
	Stream      bool               `json:"stream"`
	Routing     map[string]any     `json:"routing"`
	PresetID    string             `json:"presetId"`
}

func (s *Server) handleInferChat(c *gin.Context) {
	var req chatReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Model) == "" {
		errs = append(errs, FieldError{Field: "model", Message: "模型不能为空"})
	}
	if len(req.Messages) == 0 {
		errs = append(errs, FieldError{Field: "messages", Message: "messages 不能为空"})
	} else if len(req.Messages) > 50 {
		errs = append(errs, FieldError{Field: "messages", Message: "消息数不能超过 50 条"})
	}
	messages := make([]map[string]string, 0, len(req.Messages))
	totalLen := 0
	for i, msg := range req.Messages {
		role := strings.TrimSpace(msg.Role)
		switch role {
		case "system", "user", "assistant", "tool":
		default:
			errs = append(errs, FieldError{Field: fmt.Sprintf("messages[%d].role", i), Message: "角色不合法"})
		}
		if strings.TrimSpace(msg.Content) == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("messages[%d].content", i), Message: "消息内容不能为空"})
		}
		totalLen += utf8.RuneCountInString(msg.Content)
		messages = append(messages, map[string]string{"role": role, "content": msg.Content})
	}
	if totalLen > 32000 {
		errs = append(errs, FieldError{Field: "messages", Message: "消息总长度不能超过 32000 字符"})
	}
	temp := 0.7
	if req.Temperature != nil {
		temp = *req.Temperature
		if temp < 0 || temp > 2 {
			errs = append(errs, FieldError{Field: "temperature", Message: "temperature 须在 0-2 之间"})
		}
	}
	maxTok := 512
	if req.MaxTokens != nil {
		maxTok = *req.MaxTokens
		if maxTok < 1 || maxTok > 4096 {
			errs = append(errs, FieldError{Field: "maxTokens", Message: "maxTokens 须在 1-4096 之间"})
		}
	}
	if len(errs) > 0 {
		s.bad(c, "推理请求参数校验失败", errs...)
		return
	}
	var m Model
	if err := s.db.Where("id = ?", req.Model).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if m.Status == "下线" {
		s.conflict(c, "模型已下线，不可调用")
		return
	}
	key, authStatus, authCode, authMsg := validateBearerToken(c, s)
	if authCode != "" {
		s.audit(c, "API 鉴权", "令牌校验", "动态令牌校验失败："+authMsg, "拒绝", authStatus == http.StatusForbidden)
		s.fail(c, authStatus, authCode, authMsg, "")
		return
	}
	if key == nil {
		s.fail(c, http.StatusUnauthorized, "AUTH_REQUIRED", "调用推理接口必须携带 Authorization: Bearer <动态令牌>", "")
		return
	}
	var supplier Supplier
	if m.SupplierID != "" {
		_ = s.db.Where("id = ?", m.SupplierID).First(&supplier).Error
	}
	if !apiKeyAllowsModel(*key, m) || !apiKeyAllowsSupplier(*key, supplier) {
		s.audit(c, "API 鉴权", "密钥范围校验", fmt.Sprintf("调用密钥 %s 越权访问模型 %s / 供应商 %s", key.ID, m.ID, m.SupplierID), "拒绝", true)
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "调用密钥未授权该模型或供应商范围", "请检查密钥设置中的模型/供应商范围")
		return
	}
	now := time.Now().UTC()
	_ = s.db.Model(&ApiKey{}).Where("id = ?", key.ID).Update("last_called_at", now).Error
	level := s.usageLevelForRole(c.GetString("role"))
	policy := s.policyForLevel(level)
	estimated := estimatePromptTokens(messages)
	if key != nil {
		if exceeded, detail, retryAfter := s.apiKeyQuotaExceeded(key, estimated, now); exceeded {
			c.Header("Retry-After", strconv.Itoa(retryAfter))
			s.audit(c, "限流", "密钥额度拦截", fmt.Sprintf("调用密钥 %s 额度超限：%s", key.ID, detail), "拒绝", false)
			s.fail(c, http.StatusTooManyRequests, "QUOTA_EXCEEDED", detail, "请等待额度周期重置或新建更高额度密钥")
			return
		}
	}
	limiterKey := "role:" + level
	if key != nil {
		limiterKey = "key:" + key.ID
		if policy == nil {
			policy = s.policyForLevel("L1")
		}
	}
	if policy != nil {
		decision := s.limiter.Check(limiterKey, policy.RPM, policy.TPM, estimated, now)
		if !decision.Allowed {
			s.recordRateLimitHit(fmt.Sprintf("%s · %s", policy.Level, policy.Name), decision.Dimension, decision.Current, decision.Limit, decision.RetryAfterSec)
			c.Header("Retry-After", strconv.Itoa(decision.RetryAfterSec))
			s.audit(c, "限流", "请求限流拦截", fmt.Sprintf("维度 %s 当前 %d/上限 %d，建议 %d 秒后重试", decision.Dimension, decision.Current, decision.Limit, decision.RetryAfterSec), "拒绝", false)
			s.fail(c, http.StatusTooManyRequests, "RATE_LIMITED", "请求超过限流阈值，请稍后重试", fmt.Sprintf("维度 %s 当前 %d/上限 %d，建议 %d 秒后重试", decision.Dimension, decision.Current, decision.Limit, decision.RetryAfterSec))
			return
		}
	}
	out, res := s.callModelTrialAI(c.Request.Context(), m.ID, messages, temp, maxTok, req.Stream, requestID(c))
	if policy != nil && out.TotalTokens > 0 {
		s.limiter.AdjustTokens(limiterKey, out.TotalTokens-estimated, now)
	}
	bd := s.boundary()
	bd.Model = out.Model
	run := AIRun{
		ID: newID("airun"), Kind: "model_trial", RequestID: requestID(c), ModelRequested: m.ID,
		ModelReturned: out.Model, InputExcerpt: sanitizeExcerpt(joinMessages(messages), 500),
		OutputExcerpt: sanitizeExcerpt(out.Reply, 500), Candidates: rawJSON([]any{}),
		LatencyMs: out.LatencyMs, PromptTokens: out.PromptTokens, CompletionTokens: out.CompletionTokens,
		TotalTokens: out.TotalTokens, Status: out.Status, Degraded: out.Degraded, DegradedReason: out.DegradedReason,
		NeedsReview: true, Boundary: rawJSON(bd), ActorRole: c.GetString("role"), CreatedAt: now,
	}
	if req.Stream && strings.Contains(strings.ToLower(res.ContentType), "text/event-stream") && len(res.Body) > 0 {
		run.Status = "ok"
		run.Degraded = false
		run.DegradedReason = ""
		run.OutputExcerpt = sanitizeExcerpt(string(res.Body), 500)
		_ = s.db.Create(&run).Error
		s.recordInferenceUsage(c, m, key, out, now)
		s.audit(c, "统一推理", "流式推理调用", fmt.Sprintf("模型 %s 流式推理调用", m.ID), "通过", false)
		c.Data(http.StatusOK, "text/event-stream; charset=utf-8", res.Body)
		return
	}
	if err := s.db.Create(&run).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.recordInferenceUsage(c, m, key, out, now)
	auditResult := "通过"
	if out.Degraded {
		auditResult = "失败"
	}
	s.audit(c, "统一推理", "实时推理调用", fmt.Sprintf("模型 %s 推理请求，实际模型 %s，状态 %s", m.ID, out.Model, out.Status), auditResult, false)
	choices := make([]gin.H, 0)
	if out.Reply != "" {
		choices = append(choices, gin.H{
			"message":      gin.H{"role": "assistant", "content": out.Reply},
			"finishReason": "stop",
		})
	}
	degradedReason := any(nil)
	if out.DegradedReason != "" {
		degradedReason = out.DegradedReason
	}
	usage := gin.H{"promptTokens": out.PromptTokens, "completionTokens": out.CompletionTokens, "totalTokens": out.TotalTokens}
	s.ok(c, gin.H{
		"id":             newID("chatcmpl"),
		"requestId":      requestID(c),
		"model":          m.ID,
		"modelReturned":  out.Model,
		"choices":        choices,
		"usage":          usage,
		"latencyMs":      out.LatencyMs,
		"status":         out.Status,
		"degraded":       out.Degraded,
		"degradedReason": degradedReason,
		"needsReview":    true,
		"boundary":       bd,
	})
}

func (s *Server) recordInferenceUsage(c *gin.Context, m Model, key *ApiKey, out aiTrialOutcome, now time.Time) {
	day := now.Format("2006-01-02")
	credits := float64(out.TotalTokens) * 0.00002
	tps := 0.0
	if out.LatencyMs > 0 && out.CompletionTokens > 0 {
		tps = float64(out.CompletionTokens) / (float64(out.LatencyMs) / 1000.0)
	}
	keyRef := "sk-****anon"
	if key != nil && key.KeyPrefix != "" {
		keyRef = key.KeyPrefix
	}
	_ = s.db.Transaction(func(tx *gorm.DB) error {
		var us UsageStat
		id := day + "-" + m.ID
		err := tx.Where("id = ?", id).First(&us).Error
		ok := !out.Degraded && out.Status == "ok"
		if err == gorm.ErrRecordNotFound {
			us = UsageStat{
				ID: id, Day: day, ModelID: m.ID, SupplierID: m.SupplierID,
				Calls: 1, InputTokens: int64(out.PromptTokens), OutputTokens: int64(out.CompletionTokens),
				Credits: credits, DemoData: false,
			}
			if ok {
				us.SuccessCalls = 1
			}
			if err := tx.Create(&us).Error; err != nil {
				return err
			}
		} else if err == nil {
			updates := map[string]any{
				"calls":         gorm.Expr("calls + ?", 1),
				"input_tokens":  gorm.Expr("input_tokens + ?", int64(out.PromptTokens)),
				"output_tokens": gorm.Expr("output_tokens + ?", int64(out.CompletionTokens)),
				"credits":       gorm.Expr("credits + ?", credits),
			}
			if ok {
				updates["success_calls"] = gorm.Expr("success_calls + ?", 1)
			}
			if err := tx.Model(&UsageStat{}).Where("id = ?", id).Updates(updates).Error; err != nil {
				return err
			}
		}
		status := "成功"
		if out.Degraded {
			status = "降级"
		}
		logRow := CallLog{
			ID: newID("call"), OccurredAt: now, KeyID: keyRef, ModelID: m.ID,
			TTFTMs: out.LatencyMs, TPS: round2(tps), TotalTokens: int64(out.TotalTokens),
			Credits: credits, Status: status,
		}
		return tx.Create(&logRow).Error
	})
}

// ---------- Batch ----------

func (s *Server) handleListBatchTasks(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&BatchTask{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if modelID := strings.TrimSpace(c.Query("modelId")); modelID != "" {
		q = q.Where("model_id = ?", modelID)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR file_name LIKE ? OR id LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []BatchTask
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type batchTaskCreateReq struct {
	Name        string `json:"name"`
	ModelID     string `json:"modelId"`
	FileName    string `json:"fileName"`
	FileSize    int64  `json:"fileSize"`
	FileLines   int    `json:"fileLines"`
	Content     string `json:"content"`
	MaxWaitDays int    `json:"maxWaitDays"`
}

func (s *Server) handleCreateBatchTask(c *gin.Context) {
	var req batchTaskCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "任务名称不能为空"})
	}
	if strings.TrimSpace(req.ModelID) == "" {
		errs = append(errs, FieldError{Field: "modelId", Message: "模型不能为空"})
	} else {
		var cnt int64
		_ = s.db.Model(&Model{}).Where("id = ?", req.ModelID).Count(&cnt).Error
		if cnt == 0 {
			errs = append(errs, FieldError{Field: "modelId", Message: "模型不存在"})
		}
	}
	if strings.TrimSpace(req.FileName) == "" {
		errs = append(errs, FieldError{Field: "fileName", Message: "文件名不能为空"})
	} else if !strings.HasSuffix(strings.ToLower(req.FileName), ".jsonl") {
		errs = append(errs, FieldError{Field: "fileName", Message: "仅支持 .jsonl 文件"})
	}
	if len(errs) > 0 {
		s.bad(c, "批量任务参数校验失败", errs...)
		return
	}
	maxMB := configIntValue(s.db, "batch_max_file_mb", 100)
	if maxMB <= 0 {
		maxMB = 100
	}
	maxBytes := int64(maxMB) * 1024 * 1024
	fileSize := req.FileSize
	if fileSize <= 0 && req.Content != "" {
		fileSize = int64(len(req.Content))
	}
	if fileSize > maxBytes {
		s.fail(c, http.StatusRequestEntityTooLarge, "PAYLOAD_TOO_LARGE", fmt.Sprintf("文件大小超过 %dMB 上限", maxMB), fmt.Sprintf("当前 %d 字节，上限 %d 字节", fileSize, maxBytes))
		return
	}
	maxLines := configIntValue(s.db, "batch_max_lines", 50000)
	if maxLines <= 0 {
		maxLines = 50000
	}
	fileLines := req.FileLines
	contentLines := 0
	if req.Content != "" {
		lines := strings.Split(req.Content, "\n")
		for i, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				continue
			}
			contentLines++
			var obj map[string]any
			if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
				s.bad(c, "批量文件内容不是合法 JSONL", FieldError{Field: "content", Message: fmt.Sprintf("第 %d 行不是合法 JSON 对象", i+1)})
				return
			}
		}
		if fileLines <= 0 {
			fileLines = contentLines
		}
		if contentLines > maxLines {
			s.bad(c, fmt.Sprintf("批量任务条数超过 %d 条上限", maxLines), FieldError{Field: "fileLines", Message: fmt.Sprintf("当前 %d 条，上限 %d 条", contentLines, maxLines)})
			return
		}
	}
	if fileLines > maxLines {
		s.bad(c, fmt.Sprintf("批量任务条数超过 %d 条上限", maxLines), FieldError{Field: "fileLines", Message: fmt.Sprintf("当前 %d 条，上限 %d 条", fileLines, maxLines)})
		return
	}
	if fileLines <= 0 {
		fileLines = 1
	}
	now := time.Now().UTC()
	task := BatchTask{
		ID: newID("batch"), Name: strings.TrimSpace(req.Name), ModelID: req.ModelID,
		FileName: req.FileName, FileSize: fileSize, FileLines: fileLines,
		Status: "queued", Progress: 0, SuccessCount: 0, FailedCount: 0,
		Results: rawJSON([]any{}), CreatedAt: now,
	}
	if err := s.db.Create(&task).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "统一推理", "创建批量推理任务", fmt.Sprintf("创建批量任务 %s，模型 %s，%d 条", task.ID, task.ModelID, fileLines), "通过", false)
	s.created(c, task)
}

func (s *Server) handleGetBatchTask(c *gin.Context) {
	var task BatchTask
	if err := s.db.Where("id = ?", c.Param("id")).First(&task).Error; err != nil {
		s.notFound(c, "批量任务不存在")
		return
	}
	s.ok(c, task)
}

func (s *Server) handleCancelBatchTask(c *gin.Context) {
	var task BatchTask
	if err := s.db.Where("id = ?", c.Param("id")).First(&task).Error; err != nil {
		s.notFound(c, "批量任务不存在")
		return
	}
	if task.Status != "queued" && task.Status != "running" {
		s.audit(c, "统一推理", "取消批量推理任务", fmt.Sprintf("批量任务 %s 状态 %s 不可取消", task.ID, task.Status), "拒绝", false)
		s.conflict(c, fmt.Sprintf("非法状态跳转：%s 状态不可取消", task.Status))
		return
	}
	now := time.Now().UTC()
	if err := s.db.Model(&BatchTask{}).Where("id = ?", task.ID).Updates(map[string]any{
		"status": "canceled", "finished_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", task.ID).First(&task).Error
	s.audit(c, "统一推理", "取消批量推理任务", fmt.Sprintf("取消批量任务 %s", task.ID), "通过", false)
	s.ok(c, task)
}

// ---------- Tokens ----------

type tokenCreateReq struct {
	KeyID         string `json:"keyId"`
	SigningSecret string `json:"signingSecret"`
	TTLSec        int    `json:"ttlSec"`
}

func (s *Server) handleCreateToken(c *gin.Context) {
	var req tokenCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.KeyID) == "" {
		errs = append(errs, FieldError{Field: "keyId", Message: "keyId 不能为空"})
	}
	if strings.TrimSpace(req.SigningSecret) == "" {
		errs = append(errs, FieldError{Field: "signingSecret", Message: "signingSecret 不能为空"})
	}
	ttl := req.TTLSec
	if ttl == 0 {
		ttl = 300
	}
	if ttl < 60 || ttl > 3600 {
		errs = append(errs, FieldError{Field: "ttlSec", Message: "ttlSec 须在 60-3600 秒之间"})
	}
	if len(errs) > 0 {
		s.bad(c, "令牌生成参数校验失败", errs...)
		return
	}
	var key ApiKey
	if err := s.db.Where("id = ?", req.KeyID).First(&key).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	now := time.Now().UTC()
	expires := now.Add(time.Duration(ttl) * time.Second)
	recordHistory := func(result, reason string) {
		hist := KeyTokenHistory{
			ID: newID("tokhist"), KeyID: key.ID, TTLSec: ttl, ExpiresAt: expires,
			Result: result, FailReason: reason, CreatedAt: now,
		}
		_ = s.db.Create(&hist).Error
	}
	if key.Status == "停用" {
		recordHistory("失败", "密钥已停用")
		s.audit(c, "API 鉴权", "生成动态令牌", fmt.Sprintf("密钥 %s 已停用，令牌生成被拒", key.ID), "拒绝", true)
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "调用密钥已停用，无法生成动态令牌", "")
		return
	}
	if key.ExpiresAt != nil && key.ExpiresAt.Before(now) {
		recordHistory("失败", "密钥已过期")
		s.audit(c, "API 鉴权", "生成动态令牌", fmt.Sprintf("密钥 %s 已过期，令牌生成被拒", key.ID), "拒绝", true)
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "调用密钥已过期，无法生成动态令牌", "")
		return
	}
	secret := decryptSecret(key.SecretEnc)
	if secret == "" || subtle.ConstantTimeCompare([]byte(secret), []byte(req.SigningSecret)) != 1 {
		recordHistory("失败", "签名密钥无效")
		s.audit(c, "API 鉴权", "生成动态令牌", fmt.Sprintf("密钥 %s 签名密钥校验失败", key.ID), "拒绝", true)
		s.fail(c, http.StatusUnauthorized, "UNAUTHENTICATED", "签名密钥无效", "")
		return
	}
	expEpoch := expires.Unix()
	nonce := randomHex(12)
	signature := hmacHex(req.SigningSecret, key.ID+"|"+strconv.FormatInt(expEpoch, 10)+"|"+nonce)
	authorization := "Bearer " + key.ID + ":" + strconv.FormatInt(expEpoch, 10) + ":" + nonce + ":" + signature
	recordHistory("成功", "")
	s.audit(c, "API 鉴权", "生成动态令牌", fmt.Sprintf("为密钥 %s 生成动态令牌，有效期 %d 秒", key.ID, ttl), "通过", false)
	s.ok(c, gin.H{
		"authorization": authorization,
		"expiresIn":     ttl,
		"expiresAt":     expires.Format(time.RFC3339),
		"keyId":         key.ID,
		"warning":       "动态令牌仅在有效期内可用，每次签名不同；请勿将令牌明文写入日志或配置",
	})
}

func (s *Server) handleTokenHistory(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&KeyTokenHistory{})
	role := c.GetString("role")
	if role == "developer" {
		allowed := s.developerAPIKeyIDs()
		if keyID := strings.TrimSpace(c.Query("keyId")); keyID != "" {
			found := false
			for _, id := range allowed {
				if id == keyID {
					found = true
					break
				}
			}
			if !found {
				s.audit(c, "API 鉴权", "查看令牌历史", "应用开发者越权查看非本人密钥令牌历史被拒绝", "拒绝", true)
				s.fail(c, 403, "FORBIDDEN", "应用开发者仅可查看本人应用密钥的令牌历史", "已记录安全审计")
				return
			}
		}
		if len(allowed) == 0 {
			s.ok(c, paginated([]gin.H{}, 0, page, pageSize))
			return
		}
		q = q.Where("key_id IN ?", allowed)
	}
	if keyID := strings.TrimSpace(c.Query("keyId")); keyID != "" {
		q = q.Where("key_id = ?", keyID)
	}
	if result := strings.TrimSpace(c.Query("result")); result != "" {
		q = q.Where("result = ?", result)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []KeyTokenHistory
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

// ---------- API service / multi-model ----------

func (s *Server) handleAPIServiceCapabilities(c *gin.Context) {
	s.ok(c, gin.H{
		"apis": []gin.H{
			{"code": "model_service", "name": "模型服务 API", "desc": "通用大模型与农业行业大模型按需调用，支持 temperature 等参数控制专业度"},
			{"code": "knowledge_assistant", "name": "知识助手 API", "desc": "封装农业知识图谱查询能力，自然语言检索权威农业法规与资料"},
			{"code": "qa_service", "name": "问答 API", "desc": "端到端一体化农技咨询方案，内置多轮对话管理与上下文跟踪"},
		},
		"underlying": []string{
			"基础语言模型服务",
			"多模态模型服务",
			"密钥管理服务",
			"场景类服务（联网搜索）",
			"会话服务",
			"文件服务",
		},
		"demoData": true,
	})
}

func (s *Server) handleMultiModelOverview(c *gin.Context) {
	var models []Model
	_ = s.db.Order("created_at asc").Find(&models).Error
	seenTypes := map[string]bool{}
	types := []string{}
	for _, m := range models {
		if m.CapabilityType != "" && !seenTypes[m.CapabilityType] {
			seenTypes[m.CapabilityType] = true
			types = append(types, m.CapabilityType)
		}
	}
	if len(types) == 0 {
		types = []string{"语言模型", "多模态理解", "图片生成", "视频生成", "语音识别", "语音生成", "嵌入式表示"}
	}
	var suppliers []Supplier
	_ = s.db.Order("created_at asc").Find(&suppliers).Error
	vendors := make([]gin.H, 0, len(suppliers))
	for _, sp := range suppliers {
		vendors = append(vendors, supplierResponseMap(s, sp))
	}
	frameworks := []gin.H{
		{"code": "mindie", "name": "MindIE", "layers": []string{"请求格式", "参数体系", "输出结构", "流式协议"}, "status": "已适配"},
		{"code": "mindspore", "name": "MindSpore", "layers": []string{"参数体系", "流式协议"}, "status": "已适配"},
		{"code": "paddlepaddle", "name": "PaddlePaddle", "layers": []string{"请求格式", "输出结构"}, "status": "已适配"},
		{"code": "openai_compatible", "name": "开放标准接入", "layers": []string{"请求格式", "参数体系", "输出结构", "流式协议"}, "status": "已适配"},
	}
	var agents []A2AAgent
	_ = s.db.Order("created_at asc").Find(&agents).Error
	ranking := make([]gin.H, 0, len(agents))
	for i, a := range agents {
		if i >= 5 {
			break
		}
		calls := 318920 - i*42000
		if calls < 1000 {
			calls = 1000
		}
		tokens := 208000000 - i*36000000
		if tokens < 1000000 {
			tokens = 1000000
		}
		ranking = append(ranking, gin.H{
			"rank":        i + 1,
			"agent":       a.Name,
			"calls":       calls,
			"tokens":      tokens,
			"successRate": round2(99.8 - float64(i)*0.2),
		})
	}
	s.ok(c, gin.H{
		"types":        types,
		"vendors":      vendors,
		"frameworks":   frameworks,
		"agentRanking": ranking,
		"demoData":     true,
	})
}

// ---------- Orchestration ----------

type orchestrationSaveReq struct {
	Name  string           `json:"name"`
	Nodes []map[string]any `json:"nodes"`
	Edges json.RawMessage  `json:"edges"`
}

func normalizeEdgesReq(raw json.RawMessage) []map[string]string {
	out := []map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out
	}
	var objEdges []map[string]any
	if err := json.Unmarshal(raw, &objEdges); err == nil {
		for _, e := range objEdges {
			from := anyString(e["from"])
			if from == "" {
				from = anyString(e["source"])
			}
			to := anyString(e["to"])
			if to == "" {
				to = anyString(e["target"])
			}
			out = append(out, map[string]string{"from": from, "to": to})
		}
		return out
	}
	var arrEdges [][]string
	if err := json.Unmarshal(raw, &arrEdges); err == nil {
		for _, e := range arrEdges {
			if len(e) >= 2 {
				out = append(out, map[string]string{"from": e[0], "to": e[1]})
			}
		}
	}
	return out
}

func anyString(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return ""
}

func validateOrchestration(nodes []map[string]any, edges []map[string]string) []FieldError {
	errs := []FieldError{}
	if len(nodes) == 0 {
		return []FieldError{{Field: "nodes", Message: "编排至少需要一个节点"}}
	}
	ids := map[string]bool{}
	types := map[string]string{}
	for i, n := range nodes {
		id := strings.TrimSpace(anyString(n["id"]))
		if id == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("nodes[%d].id", i), Message: "节点 ID 不能为空"})
			continue
		}
		if ids[id] {
			errs = append(errs, FieldError{Field: fmt.Sprintf("nodes[%d].id", i), Message: "节点 ID 重复：" + id})
		}
		ids[id] = true
		typ := strings.TrimSpace(anyString(n["type"]))
		if typ == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("nodes[%d].type", i), Message: "节点类型不能为空"})
		}
		types[id] = typ
		if strings.TrimSpace(anyString(n["name"])) == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("nodes[%d].name", i), Message: "节点名称不能为空"})
		}
	}
	if len(errs) > 0 {
		return errs
	}
	entryID := ""
	entryCount := 0
	for id, typ := range types {
		if typ == "http_entry" {
			entryCount++
			entryID = id
		}
	}
	if entryCount != 1 {
		errs = append(errs, FieldError{Field: "nodes", Message: "编排必须且仅有一个 HTTP 入口节点（http_entry）"})
	}
	adj := map[string][]string{}
	inDeg := map[string]int{}
	outDeg := map[string]int{}
	seenEdge := map[string]bool{}
	for i, e := range edges {
		from, to := strings.TrimSpace(e["from"]), strings.TrimSpace(e["to"])
		if from == "" || to == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("edges[%d]", i), Message: "边的起点与终点不能为空"})
			continue
		}
		if !ids[from] || !ids[to] {
			errs = append(errs, FieldError{Field: fmt.Sprintf("edges[%d]", i), Message: "边引用了不存在的节点"})
			continue
		}
		key := from + "->" + to
		if seenEdge[key] {
			continue
		}
		seenEdge[key] = true
		adj[from] = append(adj[from], to)
		inDeg[to]++
		outDeg[from]++
	}
	for id, deg := range outDeg {
		if deg > 1 {
			errs = append(errs, FieldError{Field: "nodes", Message: "节点分支数必须为 1 或终点：" + id})
		}
	}
	// 环路检测
	state := map[string]int{}
	var dfs func(string) bool
	dfs = func(id string) bool {
		state[id] = 1
		for _, next := range adj[id] {
			if state[next] == 1 {
				return true
			}
			if state[next] == 0 && dfs(next) {
				return true
			}
		}
		state[id] = 2
		return false
	}
	cycle := false
	for id := range ids {
		if state[id] == 0 && dfs(id) {
			cycle = true
			break
		}
	}
	if cycle {
		errs = append(errs, FieldError{Field: "edges", Message: "编排存在环路，禁止保存"})
	}
	if entryCount == 1 && !cycle {
		visited := map[string]bool{}
		queue := []string{entryID}
		visited[entryID] = true
		for len(queue) > 0 {
			cur := queue[0]
			queue = queue[1:]
			for _, next := range adj[cur] {
				if !visited[next] {
					visited[next] = true
					queue = append(queue, next)
				}
			}
		}
		for id := range ids {
			if !visited[id] {
				errs = append(errs, FieldError{Field: "nodes", Message: "存在孤立节点：" + id})
			}
		}
	}
	return errs
}

func (s *Server) handleListOrchestrations(c *gin.Context) {
	var list []Orchestration
	if err := s.db.Order("updated_at desc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, list)
}

func (s *Server) handleCreateOrchestration(c *gin.Context) {
	var req orchestrationSaveReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := validateOrchestration(req.Nodes, normalizeEdgesReq(req.Edges))
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "编排名称不能为空"})
	}
	if len(errs) > 0 {
		s.audit(c, "多模型编排", "新建编排", fmt.Sprintf("编排校验失败：%s", req.Name), "失败", false)
		s.bad(c, "编排校验失败", errs...)
		return
	}
	now := time.Now().UTC()
	orch := Orchestration{
		ID: newID("orch"), Name: strings.TrimSpace(req.Name), Nodes: rawJSON(req.Nodes),
		Edges: rawJSON(normalizeEdgesReq(req.Edges)), Status: "已保存",
		UpdatedBy: actorDisplay(c.GetString("role")), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.db.Create(&orch).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "多模型编排", "新建编排", fmt.Sprintf("新建编排 %s（%s）", orch.ID, orch.Name), "通过", false)
	s.created(c, orch)
}

func (s *Server) handleGetOrchestration(c *gin.Context) {
	var orch Orchestration
	if err := s.db.Where("id = ?", c.Param("id")).First(&orch).Error; err != nil {
		s.notFound(c, "编排不存在")
		return
	}
	s.ok(c, orch)
}

func (s *Server) handleSaveOrchestration(c *gin.Context) {
	var orch Orchestration
	if err := s.db.Where("id = ?", c.Param("id")).First(&orch).Error; err != nil {
		s.notFound(c, "编排不存在")
		return
	}
	var req orchestrationSaveReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := validateOrchestration(req.Nodes, normalizeEdgesReq(req.Edges))
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "编排名称不能为空"})
	}
	if len(errs) > 0 {
		s.audit(c, "多模型编排", "保存编排", fmt.Sprintf("编排 %s 校验失败：%s", orch.ID, req.Name), "失败", false)
		s.bad(c, "编排校验失败", errs...)
		return
	}
	now := time.Now().UTC()
	if err := s.db.Model(&Orchestration{}).Where("id = ?", orch.ID).Updates(map[string]any{
		"name": strings.TrimSpace(req.Name), "nodes": rawJSON(req.Nodes), "edges": rawJSON(normalizeEdgesReq(req.Edges)),
		"status": "已保存", "updated_by": actorDisplay(c.GetString("role")), "updated_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", orch.ID).First(&orch).Error
	s.audit(c, "多模型编排", "保存编排", fmt.Sprintf("保存编排 %s（%s）", orch.ID, orch.Name), "通过", false)
	s.ok(c, orch)
}

func (s *Server) handleDeleteOrchestration(c *gin.Context) {
	var orch Orchestration
	if err := s.db.Where("id = ?", c.Param("id")).First(&orch).Error; err != nil {
		s.notFound(c, "编排不存在")
		return
	}
	if err := s.db.Where("id = ?", orch.ID).Delete(&Orchestration{}).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "多模型编排", "删除编排", fmt.Sprintf("删除编排 %s（%s）", orch.ID, orch.Name), "通过", false)
	s.ok(c, gin.H{"id": orch.ID, "deleted": true})
}
