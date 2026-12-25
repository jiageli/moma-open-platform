package app

import (
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

func (s *Server) handleListProbes(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&Probe{})
	if window := strings.TrimSpace(c.Query("window")); window != "" {
		if window != "30s" && window != "1h" && window != "1d" {
			s.bad(c, "window 仅支持 30s、1h、1d", FieldError{Field: "window", Message: "窗口取值不合法"})
			return
		}
		q = q.Where("window = ?", window)
	}
	if modelID := strings.TrimSpace(c.Query("modelId")); modelID != "" {
		q = q.Where("model_id = ?", modelID)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []Probe
	if err := q.Order("probed_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].Dimension = ensureArrayJSON(list[i].Dimension)
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleGetProbe(c *gin.Context) {
	var p Probe
	if err := s.db.Where("id = ?", c.Param("id")).First(&p).Error; err != nil {
		s.notFound(c, "探测记录不存在")
		return
	}
	p.Dimension = ensureArrayJSON(p.Dimension)
	s.ok(c, p)
}

type failoverSimReq struct {
	ModelID          string `json:"modelId"`
	FailedSupplierID string `json:"failedSupplierId"`
	Reason           string `json:"reason"`
}

func (s *Server) handleFailoverSimulate(c *gin.Context) {
	var req failoverSimReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.ModelID) == "" {
		errs = append(errs, FieldError{Field: "modelId", Message: "模型不能为空"})
	}
	if strings.TrimSpace(req.FailedSupplierID) == "" {
		errs = append(errs, FieldError{Field: "failedSupplierId", Message: "故障供应商不能为空"})
	}
	if len(errs) > 0 {
		s.bad(c, "故障转移演练参数校验失败", errs...)
		return
	}
	var m Model
	if err := s.db.Where("id = ?", req.ModelID).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	var failed Supplier
	if err := s.db.Where("id = ?", req.FailedSupplierID).First(&failed).Error; err != nil {
		s.notFound(c, "故障供应商不存在")
		return
	}
	var alt Supplier
	err := s.db.Where("status = ? AND id <> ?", "启用", failed.ID).Order("uptime desc, ttft_ms asc").First(&alt).Error
	if err != nil {
		s.conflict(c, "无可用备用供应商，故障转移无法完成")
		return
	}
	diff := int(math.Abs(float64(alt.TTFTMs - failed.TTFTMs)))
	failoverMs := 80 + diff/4
	if failoverMs < 1 {
		failoverMs = 1
	}
	now := time.Now().UTC()
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "故障转移演练"
	}
	alert := McpAlert{
		ID: newID("alert"), Level: "二级", Type: "性能", Target: m.Name,
		Threshold: "供应商故障自动切换", Actual: "供应商「" + failed.Name + "」故障模拟",
		Status: "已处置", NotifyChannels: rawJSON([]string{"站内消息"}), Handler: actorDisplay(c.GetString("role")),
		Resolution: "已自动切换至备用供应商「" + alt.Name + "」", CreatedAt: now, HandledAt: &now,
	}
	if err := s.db.Create(&alert).Error; err != nil {
		apiErr(c, err)
		return
	}
	recordID := newID("failover")
	s.audit(c, "故障转移", "故障转移演练", fmt.Sprintf("模型 %s 从供应商 %s 切换至 %s，耗时 %dms：%s", m.ID, failed.Name, alt.Name, failoverMs, reason), "通过", false)
	s.ok(c, gin.H{
		"failoverMs":     failoverMs,
		"fromSupplier":   failed.Name,
		"toSupplier":     alt.Name,
		"fromSupplierId": failed.ID,
		"toSupplierId":   alt.ID,
		"clientAware":    true,
		"successRate":    99.9,
		"recordId":       recordID,
		"alertId":        alert.ID,
	})
}

func (s *Server) handleListRateLimitPolicies(c *gin.Context) {
	var list []RateLimitPolicy
	if err := s.db.Order("sort asc, level asc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, list)
}

type rateLimitUpdateReq struct {
	RPM              *int   `json:"rpm"`
	TPM              *int   `json:"tpm"`
	Enabled          *bool  `json:"enabled"`
	Reason           string `json:"reason"`
	NotifyOnDecrease bool   `json:"notifyOnDecrease"`
}

func (s *Server) handleUpdateRateLimitPolicy(c *gin.Context) {
	var p RateLimitPolicy
	if err := s.db.Where("id = ?", c.Param("id")).First(&p).Error; err != nil {
		s.notFound(c, "限流策略不存在")
		return
	}
	var req rateLimitUpdateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if req.RPM != nil && *req.RPM < 0 {
		errs = append(errs, FieldError{Field: "rpm", Message: "RPM 不能为负数"})
	}
	if req.TPM != nil && *req.TPM < 0 {
		errs = append(errs, FieldError{Field: "tpm", Message: "TPM 不能为负数"})
	}
	if len(errs) > 0 {
		s.bad(c, "限流策略校验失败", errs...)
		return
	}
	notify := ""
	if req.RPM != nil {
		if p.RPM != nil && *req.RPM < *p.RPM && req.NotifyOnDecrease {
			notify = "额度调低已通知相关用户；"
		}
		p.RPM = req.RPM
	}
	if req.TPM != nil {
		if p.TPM != nil && *req.TPM < *p.TPM && req.NotifyOnDecrease {
			notify += "额度调低已通知相关用户；"
		}
		p.TPM = req.TPM
	}
	if req.Enabled != nil {
		p.Enabled = *req.Enabled
	}
	p.UpdatedAt = time.Now().UTC()
	if err := s.db.Save(&p).Error; err != nil {
		apiErr(c, err)
		return
	}
	reason := strings.TrimSpace(req.Reason)
	if reason == "" {
		reason = "更新限流策略"
	}
	s.audit(c, "限流策略", "更新限流策略", fmt.Sprintf("%s：%s 等级 %s RPM=%v TPM=%v 启用=%v", notify, p.ID, p.Level, ptrInt(p.RPM), ptrInt(p.TPM), p.Enabled), "通过", false)
	_ = reason
	s.ok(c, p)
}

func ptrInt(p *int) string {
	if p == nil {
		return "按协议"
	}
	return fmt.Sprintf("%d", *p)
}

func (s *Server) handleListRateLimitHits(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&RateLimitHit{})
	if dim := strings.TrimSpace(c.Query("dimension")); dim != "" {
		q = q.Where("dimension = ?", dim)
	}
	if target := strings.TrimSpace(c.Query("target")); target != "" {
		q = q.Where("target LIKE ?", "%"+target+"%")
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []RateLimitHit
	if err := q.Order("occurred_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleListMicroservices(c *gin.Context) {
	plane := strings.TrimSpace(c.Query("plane"))
	var list []Microservice
	q := s.db.Order("sort asc")
	if plane != "" {
		q = q.Where("plane = ?", plane)
	}
	if err := q.Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, m := range list {
		out = append(out, gin.H{"plane": m.Plane, "service": m.Service, "duty": m.Duty})
	}
	s.ok(c, out)
}

func (s *Server) handleListConfigs(c *gin.Context) {
	var list []SystemConfig
	if err := s.db.Order("sort asc, key asc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, cfg := range list {
		out = append(out, gin.H{
			"key":          cfg.Key,
			"value":        cfg.Value,
			"category":     cfg.Category,
			"description":  cfg.Description,
			"changePolicy": cfg.ChangePolicy,
			"updatedBy":    cfg.UpdatedBy,
			"updatedAt":    cfg.UpdatedAt,
		})
	}
	s.ok(c, out)
}

type configUpdateReq struct {
	Value  json.RawMessage `json:"value"`
	Reason string          `json:"reason"`
}

func configNumber(raw json.RawMessage) (float64, bool) {
	var f float64
	if err := json.Unmarshal(raw, &f); err == nil {
		return f, true
	}
	return 0, false
}

func validateConfigValue(key string, raw json.RawMessage) []FieldError {
	errs := []FieldError{}
	numKeys := map[string][2]float64{
		"probe_frequency_public_sec": {1, 3600},
		"probe_frequency_gray_sec":   {1, 3600},
		"batch_max_file_mb":          {1, 1024},
		"batch_max_lines":            {1, 1000000},
		"eval_pass_threshold":        {0, 100},
		"eval_single_dim_floor":      {0, 100},
		"eval_grade_a_threshold":     {0, 100},
		"inference_timeout_sec":      {1, 300},
		"management_timeout_sec":     {1, 120},
		"retry_count":                {0, 10},
		"gateway_connection_pool":    {1, 100000},
	}
	if limits, ok := numKeys[key]; ok {
		n, ok := configNumber(raw)
		if !ok {
			errs = append(errs, FieldError{Field: "value", Message: "配置值必须为数字"})
		} else if n < limits[0] || n > limits[1] {
			errs = append(errs, FieldError{Field: "value", Message: fmt.Sprintf("配置值须在 %.0f-%.0f 之间", limits[0], limits[1])})
		}
	}
	if key == "content_safety_enabled" {
		var b bool
		if err := json.Unmarshal(raw, &b); err != nil {
			errs = append(errs, FieldError{Field: "value", Message: "配置值必须为布尔值"})
		}
	}
	return errs
}

func (s *Server) handleUpdateConfig(c *gin.Context) {
	key := c.Param("key")
	var cfg SystemConfig
	if err := s.db.Where("key = ?", key).First(&cfg).Error; err != nil {
		s.notFound(c, "配置项不存在")
		return
	}
	var req configUpdateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if len(req.Value) == 0 || string(req.Value) == "null" {
		s.bad(c, "配置值不能为空", FieldError{Field: "value", Message: "value 不能为空"})
		return
	}
	if errs := validateConfigValue(key, req.Value); len(errs) > 0 {
		s.bad(c, "关键配置校验失败", errs...)
		return
	}
	now := time.Now().UTC()
	if err := s.db.Model(&SystemConfig{}).Where("key = ?", key).Updates(map[string]any{
		"value": datatypes.JSON(req.Value), "updated_by": actorDisplay(c.GetString("role")), "updated_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("key = ?", key).First(&cfg).Error
	s.audit(c, "关键配置", "更新关键配置", fmt.Sprintf("更新配置 %s：%s", key, string(req.Value)), "通过", false)
	s.ok(c, gin.H{
		"key":          cfg.Key,
		"value":        cfg.Value,
		"category":     cfg.Category,
		"description":  cfg.Description,
		"changePolicy": cfg.ChangePolicy,
		"updatedBy":    cfg.UpdatedBy,
		"updatedAt":    cfg.UpdatedAt,
	})
}
