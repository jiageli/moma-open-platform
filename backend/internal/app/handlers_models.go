package app

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"net/http"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func modelResponseMap(m Model) gin.H {
	statusReason := any(nil)
	if strings.TrimSpace(m.StatusReason) != "" {
		statusReason = m.StatusReason
	}
	name := m.TagName()
	_ = name
	return gin.H{
		"id":             m.ID,
		"name":           m.Name,
		"vendor":         m.Vendor,
		"supplierId":     m.SupplierID,
		"capabilityType": m.CapabilityType,
		"inputModality":  m.InputModality,
		"outputModality": m.OutputModality,
		"modality":       m.Modality,
		"contextLen":     m.ContextLen,
		"version":        m.Version,
		"endpoint":       m.Endpoint,
		"billingMode":    m.BillingMode,
		"price":          m.Price,
		"status":         m.Status,
		"tags":           jsonStrings(m.Tags),
		"zdr":            m.ZDR,
		"ttftMs":         m.TTFTMs,
		"tps":            m.TPS,
		"uptime":         m.Uptime,
		"score":          m.Score,
		"grade":          m.Grade,
		"description":    m.Description,
		"pinned":         m.Pinned,
		"demoData":       m.DemoData,
		"statusReason":   statusReason,
		"createdAt":      m.CreatedAt,
	}
}

func (m Model) TagName() string { return m.Name }

type modelCreateReq struct {
	ID             string   `json:"id"`
	Name           string   `json:"name"`
	CapabilityType string   `json:"capabilityType"`
	InputModality  string   `json:"inputModality"`
	OutputModality string   `json:"outputModality"`
	ContextLen     string   `json:"contextLen"`
	SupplierID     string   `json:"supplierId"`
	Version        string   `json:"version"`
	Endpoint       string   `json:"endpoint"`
	BillingMode    string   `json:"billingMode"`
	Tags           []string `json:"tags"`
	Description    string   `json:"description"`
}

var modelIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,63}$`)

func validBillingMode(v string) bool {
	switch v {
	case "按 Token", "按次数", "按张", "按条", "按秒":
		return true
	}
	return false
}

func validEndpointURL(v string) bool {
	lower := strings.ToLower(strings.TrimSpace(v))
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}

func (s *Server) validateModelCreate(req modelCreateReq, checkDuplicate bool) []FieldError {
	errs := []FieldError{}
	add := func(field, msg string) { errs = append(errs, FieldError{Field: field, Message: msg}) }
	if strings.TrimSpace(req.ID) == "" {
		add("id", "模型 ID 不能为空")
	} else if !modelIDPattern.MatchString(req.ID) {
		add("id", "模型 ID 仅支持字母、数字、下划线和连字符，长度 2-64")
	}
	if strings.TrimSpace(req.Name) == "" {
		add("name", "模型名称不能为空")
	}
	if strings.TrimSpace(req.CapabilityType) == "" {
		add("capabilityType", "能力类型不能为空")
	}
	if strings.TrimSpace(req.InputModality) == "" {
		add("inputModality", "输入模态不能为空")
	}
	if strings.TrimSpace(req.OutputModality) == "" {
		add("outputModality", "输出模态不能为空")
	}
	if strings.TrimSpace(req.ContextLen) == "" {
		add("contextLen", "上下文长度不能为空")
	}
	if strings.TrimSpace(req.SupplierID) == "" {
		add("supplierId", "供应商不能为空")
	} else {
		var cnt int64
		_ = s.db.Model(&Supplier{}).Where("id = ?", req.SupplierID).Count(&cnt).Error
		if cnt == 0 {
			add("supplierId", "供应商不存在")
		}
	}
	if strings.TrimSpace(req.Version) == "" {
		add("version", "版本不能为空")
	}
	if strings.TrimSpace(req.Endpoint) == "" {
		add("endpoint", "服务端点不能为空")
	} else if !validEndpointURL(req.Endpoint) {
		add("endpoint", "服务端点必须为 http:// 或 https:// 地址")
	}
	if !validBillingMode(req.BillingMode) {
		add("billingMode", "计费方式不合法")
	}
	if checkDuplicate && strings.TrimSpace(req.ID) != "" {
		var cnt int64
		_ = s.db.Model(&Model{}).Where("id = ?", req.ID).Count(&cnt).Error
		if cnt > 0 {
			add("id", "模型 ID 已存在")
		}
	}
	return errs
}

func modelReqToMap(req modelCreateReq) gin.H {
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	return gin.H{
		"id":             req.ID,
		"name":           req.Name,
		"capabilityType": req.CapabilityType,
		"inputModality":  req.InputModality,
		"outputModality": req.OutputModality,
		"contextLen":     req.ContextLen,
		"supplierId":     req.SupplierID,
		"version":        req.Version,
		"endpoint":       req.Endpoint,
		"billingMode":    req.BillingMode,
		"tags":           tags,
		"description":    req.Description,
	}
}

func (s *Server) handleListModels(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&Model{})
	role := c.GetString("role")
	if role == "guest" {
		q = q.Where("status IN ?", []string{"公开上线", "即将下线"})
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		if role == "guest" && status != "公开上线" && status != "即将下线" {
			s.ok(c, paginated([]gin.H{}, 0, page, pageSize))
			return
		}
		q = q.Where("status = ?", status)
	}
	if capType := strings.TrimSpace(c.Query("capabilityType")); capType != "" {
		q = q.Where("capability_type = ?", capType)
	}
	if supplierID := strings.TrimSpace(c.Query("supplierId")); supplierID != "" {
		q = q.Where("supplier_id = ?", supplierID)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("id LIKE ? OR name LIKE ? OR vendor LIKE ? OR description LIKE ?", like, like, like, like)
	}
	if pinned, ok := parseBoolQuery(c.Query("pinned")); ok {
		q = q.Where("pinned = ?", pinned)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var models []Model
	if err := q.Order("pinned DESC, score DESC, created_at DESC").Offset(offset).Limit(pageSize).Find(&models).Error; err != nil {
		apiErr(c, err)
		return
	}
	items := make([]gin.H, 0, len(models))
	for _, m := range models {
		items = append(items, modelResponseMap(m))
	}
	s.ok(c, paginated(items, total, page, pageSize))
}

func firstQuery(c *gin.Context, keys ...string) string {
	for _, k := range keys {
		if v := c.Query(k); v != "" {
			return v
		}
	}
	return ""
}

func (s *Server) handleValidateModel(c *gin.Context) {
	var req modelCreateReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	errs := s.validateModelCreate(req, true)
	s.ok(c, gin.H{
		"valid":      len(errs) == 0,
		"errors":     errs,
		"normalized": modelReqToMap(req),
	})
}

func (s *Server) handleCreateModel(c *gin.Context) {
	var req modelCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := s.validateModelCreate(req, false)
	if len(errs) > 0 {
		s.bad(c, "模型注册信息校验失败", errs...)
		return
	}
	var existing int64
	_ = s.db.Model(&Model{}).Where("id = ?", req.ID).Count(&existing).Error
	if existing > 0 {
		s.conflict(c, "模型 ID 已存在")
		return
	}
	var supplier Supplier
	_ = s.db.Where("id = ?", req.SupplierID).First(&supplier).Error
	tags := req.Tags
	if tags == nil {
		tags = []string{}
	}
	model := Model{
		ID:             req.ID,
		Name:           req.Name,
		Vendor:         supplier.Name,
		SupplierID:     req.SupplierID,
		CapabilityType: req.CapabilityType,
		InputModality:  req.InputModality,
		OutputModality: req.OutputModality,
		Modality:       req.InputModality,
		ContextLen:     req.ContextLen,
		Version:        req.Version,
		Endpoint:       req.Endpoint,
		BillingMode:    req.BillingMode,
		Price:          "",
		Status:         "待校验",
		Tags:           rawJSON(tags),
		ZDR:            false,
		Score:          0,
		Grade:          "C",
		Description:    req.Description,
		DemoData:       false,
		CreatedAt:      time.Now().UTC(),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&model).Error; err != nil {
			return err
		}
		ver := ModelVersion{
			ID:        newID("ver"),
			ModelID:   model.ID,
			Version:   model.Version,
			Notes:     "模型注册初始版本",
			Status:    model.Status,
			CreatedAt: time.Now().UTC(),
		}
		return tx.Create(&ver).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "生态汇聚", "注册模型", fmt.Sprintf("注册模型 %s（%s）", model.ID, model.Name), "通过", false)
	s.created(c, modelResponseMap(model))
}

func (s *Server) handleGetModel(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if c.GetString("role") == "guest" && m.Status != "公开上线" && m.Status != "即将下线" {
		s.notFound(c, "模型不存在或未公开")
		return
	}
	s.ok(c, modelResponseMap(m))
}

type modelPatchReq struct {
	Name           *string   `json:"name"`
	Version        *string   `json:"version"`
	CapabilityType *string   `json:"capabilityType"`
	ContextLen     *string   `json:"contextLen"`
	Endpoint       *string   `json:"endpoint"`
	BillingMode    *string   `json:"billingMode"`
	Tags           *[]string `json:"tags"`
	Description    *string   `json:"description"`
	Pinned         *bool     `json:"pinned"`
	StatusReason   *string   `json:"statusReason"`
}

func (s *Server) handlePatchModel(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if m.Status == "下线" {
		s.conflict(c, "已下线模型只读，不可修改；如需变更请提交新版本或新申请")
		return
	}
	var req modelPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "模型名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Version != nil {
		if strings.TrimSpace(*req.Version) == "" {
			s.bad(c, "版本不能为空", FieldError{Field: "version", Message: "不能为空"})
			return
		}
		updates["version"] = strings.TrimSpace(*req.Version)
	}
	if req.CapabilityType != nil {
		if strings.TrimSpace(*req.CapabilityType) == "" {
			s.bad(c, "能力类型不能为空", FieldError{Field: "capabilityType", Message: "不能为空"})
			return
		}
		updates["capability_type"] = strings.TrimSpace(*req.CapabilityType)
	}
	if req.ContextLen != nil {
		updates["context_len"] = strings.TrimSpace(*req.ContextLen)
	}
	if req.Endpoint != nil {
		if !validEndpointURL(*req.Endpoint) {
			s.bad(c, "服务端点格式错误", FieldError{Field: "endpoint", Message: "必须为 http:// 或 https:// 地址"})
			return
		}
		updates["endpoint"] = strings.TrimSpace(*req.Endpoint)
	}
	if req.BillingMode != nil {
		if !validBillingMode(*req.BillingMode) {
			s.bad(c, "计费方式不合法", FieldError{Field: "billingMode", Message: "计费方式不合法"})
			return
		}
		updates["billing_mode"] = *req.BillingMode
	}
	if req.Tags != nil {
		updates["tags"] = rawJSON(*req.Tags)
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	if req.Pinned != nil {
		updates["pinned"] = *req.Pinned
	}
	if req.StatusReason != nil {
		updates["status_reason"] = *req.StatusReason
	}
	if len(updates) == 0 {
		s.ok(c, modelResponseMap(m))
		return
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&Model{}).Where("id = ?", m.ID).Updates(updates).Error; err != nil {
			return err
		}
		if req.Version != nil {
			var cnt int64
			_ = tx.Model(&ModelVersion{}).Where("model_id = ? AND version = ?", m.ID, strings.TrimSpace(*req.Version)).Count(&cnt).Error
			if cnt == 0 {
				return tx.Create(&ModelVersion{
					ID: newID("ver"), ModelID: m.ID, Version: strings.TrimSpace(*req.Version),
					Notes: "更新模型版本", Status: m.Status, CreatedAt: time.Now().UTC(),
				}).Error
			}
		}
		return nil
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", m.ID).First(&m).Error
	s.audit(c, "生态汇聚", "更新模型", fmt.Sprintf("更新模型 %s 基础信息", m.ID), "通过", false)
	s.ok(c, modelResponseMap(m))
}

func configIntValue(db *gorm.DB, key string, fallback int) int {
	var cfg SystemConfig
	if err := db.Where("key = ?", key).First(&cfg).Error; err != nil {
		return fallback
	}
	var v int
	if err := jsonUnmarshal(cfg.Value, &v); err == nil {
		return v
	}
	var f float64
	if err := jsonUnmarshal(cfg.Value, &f); err == nil {
		return int(f)
	}
	return fallback
}

type modelEvalReq struct {
	TechScore      *int   `json:"techScore"`
	EffectScore    *int   `json:"effectScore"`
	SafetyScore    *int   `json:"safetyScore"`
	StabilityScore *int   `json:"stabilityScore"`
	TriggerType    string `json:"triggerType"`
	Reason         string `json:"reason"`
}

func (s *Server) handleEvaluateModel(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	var req modelEvalReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	check := func(field string, v *int) int {
		if v == nil {
			errs = append(errs, FieldError{Field: field, Message: "评分不能为空"})
			return 0
		}
		if *v < 0 || *v > 100 {
			errs = append(errs, FieldError{Field: field, Message: "评分须在 0-100 之间"})
		}
		return *v
	}
	tech := check("techScore", req.TechScore)
	effect := check("effectScore", req.EffectScore)
	safety := check("safetyScore", req.SafetyScore)
	stability := check("stabilityScore", req.StabilityScore)
	trigger := strings.TrimSpace(req.TriggerType)
	switch trigger {
	case "regular", "instant", "manual", "常规", "即时", "人工":
		if trigger == "常规" {
			trigger = "regular"
		} else if trigger == "即时" {
			trigger = "instant"
		} else if trigger == "人工" {
			trigger = "manual"
		}
	default:
		errs = append(errs, FieldError{Field: "triggerType", Message: "评估类型须为 regular/instant/manual"})
	}
	if trigger != "regular" && strings.TrimSpace(req.Reason) == "" {
		errs = append(errs, FieldError{Field: "reason", Message: "复评原因不能为空"})
	}
	if len(errs) > 0 {
		s.bad(c, "评估参数校验失败", errs...)
		return
	}
	total := (tech*30 + effect*30 + safety*20 + stability*20 + 50) / 100
	gradeThresholdA := configIntValue(s.db, "eval_grade_a_threshold", 90)
	if gradeThresholdA == 0 {
		gradeThresholdA = 90
	}
	grade := "C"
	if total >= gradeThresholdA {
		grade = "A"
	} else if total >= 80 {
		grade = "B"
	}
	passThreshold := configIntValue(s.db, "eval_pass_threshold", 85)
	if passThreshold == 0 {
		passThreshold = 85
	}
	conclusion := "不通过"
	if total >= passThreshold {
		conclusion = "通过"
	} else if total >= 70 {
		conclusion = "待改进"
	}
	floor := configIntValue(s.db, "eval_single_dim_floor", 60)
	if floor == 0 {
		floor = 60
	}
	downReview := tech < floor || effect < floor || safety < floor || stability < floor
	ev := ModelEvaluation{
		ID:             newID("eval"),
		ModelID:        m.ID,
		TechScore:      tech,
		EffectScore:    effect,
		SafetyScore:    safety,
		StabilityScore: stability,
		TotalScore:     total,
		Grade:          grade,
		Conclusion:     conclusion,
		TriggerType:    trigger,
		Reason:         strings.TrimSpace(req.Reason),
		Evaluator:      actorDisplay(c.GetString("role")),
		DownReview:     downReview,
		CreatedAt:      time.Now().UTC(),
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&ev).Error; err != nil {
			return err
		}
		return tx.Model(&Model{}).Where("id = ?", m.ID).Updates(map[string]any{"score": total, "grade": grade}).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "生态汇聚", "四维能力评估", fmt.Sprintf("模型 %s 评估总分 %d，结论 %s，触发下架评审=%v", m.ID, total, conclusion, downReview), "通过", false)
	s.ok(c, gin.H{
		"id":             ev.ID,
		"modelId":        ev.ModelID,
		"techScore":      ev.TechScore,
		"effectScore":    ev.EffectScore,
		"safetyScore":    ev.SafetyScore,
		"stabilityScore": ev.StabilityScore,
		"totalScore":     ev.TotalScore,
		"grade":          ev.Grade,
		"conclusion":     ev.Conclusion,
		"triggerType":    ev.TriggerType,
		"reason":         ev.Reason,
		"evaluator":      ev.Evaluator,
		"createdAt":      ev.CreatedAt,
		"downReview":     ev.DownReview,
	})
}

var admissionStepNames = []string{"接入申请", "材料核验", "技术评估", "安全审查", "协议签署", "灰度验证"}

type admissionReq struct {
	Step           int    `json:"step"`
	Decision       string `json:"decision"`
	Comment        string `json:"comment"`
	AttachmentName string `json:"attachmentName"`
}

func (s *Server) handleAdmitModel(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	var req admissionReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if req.Step < 1 || req.Step > 6 {
		s.bad(c, "准入步骤须在 1-6 之间", FieldError{Field: "step", Message: "步骤范围 1-6"})
		return
	}
	if req.Decision != "approve" && req.Decision != "reject" {
		s.bad(c, "准入决定须为 approve 或 reject", FieldError{Field: "decision", Message: "仅支持 approve/reject"})
		return
	}
	if req.Decision == "reject" && strings.TrimSpace(req.Comment) == "" {
		s.bad(c, "驳回必须填写原因", FieldError{Field: "comment", Message: "驳回原因不能为空"})
		return
	}
	var flow AdmissionFlow
	err := s.db.Where("model_id = ?", m.ID).Order("created_at desc").First(&flow).Error
	if err != nil {
		if err != gorm.ErrRecordNotFound {
			apiErr(c, err)
			return
		}
		flow = AdmissionFlow{
			ID: newID("flow"), ModelID: m.ID, CurrentStep: 1, Status: "进行中",
			Applicant: actorUsername(c.GetString("role")), CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
		}
		if err := s.db.Create(&flow).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	if flow.Status != "进行中" {
		s.audit(c, "生态汇聚", "准入推进", fmt.Sprintf("模型 %s 准入流程已结束，拒绝再次办理", m.ID), "拒绝", false)
		s.conflict(c, "准入流程已结束，不可修改；如需重新申请请提交新申请")
		return
	}
	if req.Step != flow.CurrentStep {
		s.audit(c, "生态汇聚", "准入推进", fmt.Sprintf("模型 %s 非法步骤跳转：当前第 %d 步，请求第 %d 步", m.ID, flow.CurrentStep, req.Step), "拒绝", false)
		s.conflict(c, fmt.Sprintf("非法准入步骤跳转：当前为第 %d 步，不能办理第 %d 步", flow.CurrentStep, req.Step))
		return
	}
	var steps []AdmissionStep
	_ = s.db.Where("flow_id = ?", flow.ID).Order("step_no asc").Find(&steps).Error
	if len(steps) == 0 {
		for i, name := range admissionStepNames {
			steps = append(steps, AdmissionStep{
				ID: newID("step"), FlowID: flow.ID, StepNo: i + 1, Name: name, Status: "待办理",
			})
		}
		for i := range steps {
			if err := s.db.Create(&steps[i]).Error; err != nil {
				apiErr(c, err)
				return
			}
		}
	}
	var current *AdmissionStep
	for i := range steps {
		if steps[i].StepNo == req.Step {
			current = &steps[i]
			break
		}
	}
	if current == nil {
		s.bad(c, "准入步骤不存在", FieldError{Field: "step", Message: "步骤不存在"})
		return
	}
	if current.Status == "通过" || current.Status == "不通过" {
		s.audit(c, "生态汇聚", "准入推进", fmt.Sprintf("模型 %s 第 %d 步已办理，拒绝修改结论", m.ID, req.Step), "拒绝", false)
		s.conflict(c, "该准入环节已办理，结论与办理人不可修改，仅可追加说明")
		return
	}
	now := time.Now().UTC()
	err = s.db.Transaction(func(tx *gorm.DB) error {
		updates := map[string]any{
			"assignee":        actorDisplay(c.GetString("role")),
			"comment":         strings.TrimSpace(req.Comment),
			"attachment_name": strings.TrimSpace(req.AttachmentName),
			"decided_at":      now,
		}
		if req.Decision == "approve" {
			updates["status"] = "通过"
			if req.Step == 6 {
				if err := tx.Model(&AdmissionFlow{}).Where("id = ?", flow.ID).Updates(map[string]any{"status": "通过", "current_step": 6, "updated_at": now}).Error; err != nil {
					return err
				}
			} else {
				if err := tx.Model(&AdmissionFlow{}).Where("id = ?", flow.ID).Updates(map[string]any{"current_step": req.Step + 1, "updated_at": now}).Error; err != nil {
					return err
				}
			}
		} else {
			updates["status"] = "不通过"
			if err := tx.Model(&AdmissionFlow{}).Where("id = ?", flow.ID).Updates(map[string]any{"status": "不通过", "updated_at": now}).Error; err != nil {
				return err
			}
		}
		return tx.Model(&AdmissionStep{}).Where("id = ?", current.ID).Updates(updates).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", m.ID).First(&m).Error
	action := "准入推进"
	if req.Decision == "reject" {
		action = "准入驳回"
	}
	s.audit(c, "生态汇聚", action, fmt.Sprintf("模型 %s 第 %d 步 %s：%s", m.ID, req.Step, admissionStepNames[req.Step-1], req.Decision), "通过", false)
	s.ok(c, modelResponseMap(m))
}

type statusChangeReq struct {
	Status      string `json:"status"`
	Reason      string `json:"reason"`
	EffectiveAt string `json:"effectiveAt"`
}

var modelTransitions = map[string][]string{
	"待校验":  {"灰度"},
	"灰度":   {"公开上线", "下线"},
	"公开上线": {"即将下线", "下线"},
	"即将下线": {"下线", "公开上线"},
	"下线":   {},
}

func (s *Server) handleModelStatus(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	var req statusChangeReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if req.Status == "" {
		errs = append(errs, FieldError{Field: "status", Message: "目标状态不能为空"})
	} else if _, ok := modelTransitions[req.Status]; !ok {
		errs = append(errs, FieldError{Field: "status", Message: "目标状态不合法"})
	}
	if strings.TrimSpace(req.Reason) == "" {
		errs = append(errs, FieldError{Field: "reason", Message: "状态变更原因不能为空"})
	}
	if len(errs) > 0 {
		s.bad(c, "状态流转参数校验失败", errs...)
		return
	}
	allowed := false
	for _, t := range modelTransitions[m.Status] {
		if t == req.Status {
			allowed = true
			break
		}
	}
	if !allowed {
		s.audit(c, "生态汇聚", "模型状态流转", fmt.Sprintf("模型 %s 非法状态跳转 %s → %s", m.ID, m.Status, req.Status), "拒绝", false)
		s.conflict(c, fmt.Sprintf("非法状态跳转：%s 不能直接变更为 %s", m.Status, req.Status))
		return
	}
	err := s.db.Model(&Model{}).Where("id = ?", m.ID).Updates(map[string]any{
		"status": req.Status, "status_reason": strings.TrimSpace(req.Reason),
	}).Error
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", m.ID).First(&m).Error
	s.audit(c, "生态汇聚", "模型状态流转", fmt.Sprintf("模型 %s 状态 %s → %s：%s", m.ID, "变更为", req.Status, req.Reason), "通过", false)
	s.ok(c, modelResponseMap(m))
}

func (s *Server) handleModelVersions(c *gin.Context) {
	if c.GetString("role") == "guest" {
		s.audit(c, "生态汇聚", "查看模型版本", "访客尝试查看模型版本被拒绝", "拒绝", true)
		s.fail(c, 403, "FORBIDDEN", "访客仅可浏览公开模型广场与模型详情", "已记录安全审计")
		return
	}
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	var versions []ModelVersion
	_ = s.db.Where("model_id = ?", m.ID).Order("created_at asc").Find(&versions).Error
	items := make([]gin.H, 0, len(versions))
	for _, v := range versions {
		item := modelResponseMap(m)
		item["id"] = m.ID
		item["version"] = v.Version
		item["versionId"] = v.ID
		item["notes"] = v.Notes
		item["versionStatus"] = v.Status
		item["versionCreatedAt"] = v.CreatedAt
		items = append(items, item)
	}
	if len(items) == 0 {
		items = append(items, modelResponseMap(m))
	}
	s.ok(c, items)
}

type modelVersionReq struct {
	Version string `json:"version"`
	Notes   string `json:"notes"`
	Status  string `json:"status"`
}

func (s *Server) handleCreateModelVersion(c *gin.Context) {
	var m Model
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "模型不存在")
		return
	}
	if m.Status == "下线" {
		s.conflict(c, "已下线模型只读，不可登记新版本")
		return
	}
	var req modelVersionReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if strings.TrimSpace(req.Version) == "" {
		s.bad(c, "版本号不能为空", FieldError{Field: "version", Message: "不能为空"})
		return
	}
	var cnt int64
	_ = s.db.Model(&ModelVersion{}).Where("model_id = ? AND version = ?", m.ID, req.Version).Count(&cnt).Error
	if cnt > 0 {
		s.conflict(c, "该模型版本已存在")
		return
	}
	status := req.Status
	if status == "" {
		status = m.Status
	}
	ver := ModelVersion{ID: newID("ver"), ModelID: m.ID, Version: strings.TrimSpace(req.Version), Notes: req.Notes, Status: status, CreatedAt: time.Now().UTC()}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&ver).Error; err != nil {
			return err
		}
		return tx.Model(&Model{}).Where("id = ?", m.ID).Update("version", ver.Version).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", m.ID).First(&m).Error
	s.audit(c, "生态汇聚", "登记模型版本", fmt.Sprintf("模型 %s 登记版本 %s", m.ID, ver.Version), "通过", false)
	s.created(c, modelResponseMap(m))
}

// ---------- Supplier ----------

func supplierResponseMap(s *Server, sp Supplier) gin.H {
	var cnt int64
	_ = s.db.Model(&Model{}).Where("supplier_id = ?", sp.ID).Count(&cnt).Error
	protocol := sp.ProtocolTemplate
	priceStrategy := sp.PriceStrategy
	if priceStrategy == "" {
		priceStrategy = "按 Token 动态定价"
	}
	return gin.H{
		"id":               sp.ID,
		"name":             sp.Name,
		"contact":          sp.Contact,
		"protocolTemplate": protocol,
		"policy":           sp.Policy,
		"zdr":              sp.ZDR,
		"status":           sp.Status,
		"endpoint":         sp.Endpoint,
		"authMasked":       sp.AuthMasked,
		"models":           int(cnt),
		"ttftMs":           sp.TTFTMs,
		"uptime":           sp.Uptime,
		"priceStrategy":    priceStrategy,
		"demoData":         sp.DemoData,
	}
}

func (s *Server) handleListSuppliers(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&Supplier{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("id LIKE ? OR name LIKE ? OR contact LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []Supplier
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	items := make([]gin.H, 0, len(list))
	for _, sp := range list {
		items = append(items, supplierResponseMap(s, sp))
	}
	s.ok(c, paginated(items, total, page, pageSize))
}

type supplierCreateReq struct {
	ID               string `json:"id"`
	Name             string `json:"name"`
	Contact          string `json:"contact"`
	ProtocolTemplate string `json:"protocolTemplate"`
	Policy           string `json:"policy"`
	ZDR              string `json:"zdr"`
	Endpoint         string `json:"endpoint"`
	Auth             string `json:"auth"`
	PriceStrategy    string `json:"priceStrategy"`
}

func (s *Server) handleCreateSupplier(c *gin.Context) {
	var req supplierCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(req.ID) == "" {
		add("id", "供应商 ID 不能为空")
	} else if !regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{1,63}$`).MatchString(req.ID) {
		add("id", "供应商 ID 格式错误")
	}
	if strings.TrimSpace(req.Name) == "" {
		add("name", "供应商名称不能为空")
	}
	if strings.TrimSpace(req.Contact) == "" {
		add("contact", "联系人不能为空")
	}
	if strings.TrimSpace(req.ProtocolTemplate) == "" {
		add("protocolTemplate", "接入协议模板不能为空")
	}
	if strings.TrimSpace(req.Policy) == "" {
		add("policy", "数据政策不能为空")
	}
	if req.ZDR != "支持" && req.ZDR != "不支持" {
		add("zdr", "零数据留存须为 支持/不支持")
	}
	if !validURL(req.Endpoint) {
		add("endpoint", "端点地址格式错误")
	}
	if len(errs) > 0 {
		s.bad(c, "供应商信息校验失败", errs...)
		return
	}
	var existing int64
	_ = s.db.Model(&Supplier{}).Where("id = ?", req.ID).Count(&existing).Error
	if existing > 0 {
		s.conflict(c, "供应商 ID 已存在")
		return
	}
	protocol := req.ProtocolTemplate
	if protocol == "" {
		protocol = "开放接口协议（OpenAI 兼容）"
	}
	sp := Supplier{
		ID:               req.ID,
		Name:             req.Name,
		Contact:          req.Contact,
		ProtocolTemplate: protocol,
		Policy:           req.Policy,
		ZDR:              req.ZDR,
		Status:           "启用",
		Endpoint:         req.Endpoint,
		AuthMasked:       maskAuth(req.Auth),
		AuthEnc:          encryptSecret(req.Auth),
		TTFTMs:           0,
		Uptime:           100,
		PriceStrategy:    req.PriceStrategy,
		DemoData:         false,
		CreatedAt:        time.Now().UTC(),
	}
	if sp.PriceStrategy == "" {
		sp.PriceStrategy = "按 Token 动态定价"
	}
	if err := s.db.Create(&sp).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "供应商管理", "新增供应商", fmt.Sprintf("新增供应商 %s（%s）", sp.ID, sp.Name), "通过", false)
	s.created(c, supplierResponseMap(s, sp))
}

func (s *Server) handleGetSupplier(c *gin.Context) {
	var sp Supplier
	if err := s.db.Where("id = ?", c.Param("id")).First(&sp).Error; err != nil {
		s.notFound(c, "供应商不存在")
		return
	}
	s.ok(c, supplierResponseMap(s, sp))
}

type supplierPatchReq struct {
	Name             *string `json:"name"`
	Contact          *string `json:"contact"`
	ProtocolTemplate *string `json:"protocolTemplate"`
	Policy           *string `json:"policy"`
	ZDR              *string `json:"zdr"`
	Endpoint         *string `json:"endpoint"`
	Auth             *string `json:"auth"`
	Status           *string `json:"status"`
	PriceStrategy    *string `json:"priceStrategy"`
	Confirm          *bool   `json:"confirm"`
}

func (s *Server) handlePatchSupplier(c *gin.Context) {
	var sp Supplier
	if err := s.db.Where("id = ?", c.Param("id")).First(&sp).Error; err != nil {
		s.notFound(c, "供应商不存在")
		return
	}
	var req supplierPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "供应商名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Contact != nil {
		updates["contact"] = *req.Contact
	}
	if req.ProtocolTemplate != nil {
		updates["protocol_template"] = *req.ProtocolTemplate
	}
	if req.Policy != nil {
		updates["policy"] = *req.Policy
	}
	if req.ZDR != nil {
		if *req.ZDR != "支持" && *req.ZDR != "不支持" {
			s.bad(c, "零数据留存须为 支持/不支持", FieldError{Field: "zdr", Message: "取值不合法"})
			return
		}
		updates["zdr"] = *req.ZDR
	}
	if req.Endpoint != nil {
		if !validURL(*req.Endpoint) {
			s.bad(c, "端点地址格式错误", FieldError{Field: "endpoint", Message: "URL 格式错误"})
			return
		}
		updates["endpoint"] = *req.Endpoint
	}
	if req.Auth != nil {
		updates["auth_masked"] = maskAuth(*req.Auth)
		updates["auth_enc"] = encryptSecret(*req.Auth)
	}
	if req.Status != nil {
		if *req.Status != "启用" && *req.Status != "停用" {
			s.bad(c, "供应商状态须为 启用/停用", FieldError{Field: "status", Message: "状态不合法"})
			return
		}
		updates["status"] = *req.Status
	}
	if req.PriceStrategy != nil {
		updates["price_strategy"] = *req.PriceStrategy
	}
	if len(updates) > 0 {
		if err := s.db.Model(&Supplier{}).Where("id = ?", sp.ID).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("id = ?", sp.ID).First(&sp).Error
	action := "编辑供应商"
	if req.Status != nil && *req.Status == "停用" {
		action = "停用供应商"
	}
	s.audit(c, "供应商管理", action, fmt.Sprintf("更新供应商 %s（%s）", sp.ID, sp.Name), "通过", false)
	s.ok(c, supplierResponseMap(s, sp))
}

func (s *Server) handleProbeSupplier(c *gin.Context) {
	var sp Supplier
	if err := s.db.Where("id = ?", c.Param("id")).First(&sp).Error; err != nil {
		s.notFound(c, "供应商不存在")
		return
	}
	result := gin.H{
		"supplierId": sp.ID,
		"status":     "通过",
		"latencyMs":  42,
		"statusCode": 200,
		"reason":     "演示登记端点校验通过，未发起外部网络调用",
		"demoData":   true,
	}
	if sp.Status == "停用" {
		result["status"] = "失败"
		result["statusCode"] = 0
		result["latencyMs"] = 0
		result["reason"] = "供应商已停用，不参与路由与连通探测"
	} else if !validURL(sp.Endpoint) {
		result["status"] = "失败"
		result["statusCode"] = 0
		result["latencyMs"] = 0
		result["reason"] = "端点地址格式无效"
	}
	s.audit(c, "供应商管理", "供应商连通探测", fmt.Sprintf("供应商 %s 探测结果：%v", sp.ID, result["status"]), "通过", false)
	s.ok(c, result)
}

type batchSupplierItem struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	CapabilityType string `json:"capabilityType"`
	Endpoint       string `json:"endpoint"`
	Version        string `json:"version"`
	BillingMode    string `json:"billingMode"`
}

type batchSupplierReq struct {
	SupplierID       string              `json:"supplierId"`
	ProtocolTemplate string              `json:"protocolTemplate"`
	Models           []batchSupplierItem `json:"models"`
}

func (s *Server) handleBatchSuppliers(c *gin.Context) {
	var req batchSupplierReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if strings.TrimSpace(req.SupplierID) == "" {
		s.bad(c, "supplierId 不能为空", FieldError{Field: "supplierId", Message: "不能为空"})
		return
	}
	var sp Supplier
	if err := s.db.Where("id = ?", req.SupplierID).First(&sp).Error; err != nil {
		s.bad(c, "供应商不存在", FieldError{Field: "supplierId", Message: "供应商不存在"})
		return
	}
	if len(req.Models) == 0 {
		s.bad(c, "批量接入模型列表不能为空", FieldError{Field: "models", Message: "至少包含一个模型"})
		return
	}
	results := make([]gin.H, 0, len(req.Models))
	seen := map[string]bool{}
	allPass := true
	for _, item := range req.Models {
		res := gin.H{
			"modelId":      item.ID,
			"protocol":     req.ProtocolTemplate,
			"connectivity": "通过",
			"result":       "公开上线",
		}
		errMsg := ""
		if strings.TrimSpace(item.ID) == "" || strings.TrimSpace(item.Name) == "" {
			errMsg = "模型 ID 与名称不能为空"
		} else if !modelIDPattern.MatchString(item.ID) {
			errMsg = "模型 ID 格式错误"
		} else if !validURL(item.Endpoint) {
			errMsg = "服务端点地址格式错误"
		} else if seen[item.ID] {
			errMsg = "批量列表内模型 ID 重复"
		} else {
			var cnt int64
			_ = s.db.Model(&Model{}).Where("id = ?", item.ID).Count(&cnt).Error
			if cnt > 0 {
				errMsg = "模型 ID 已存在"
			}
		}
		if errMsg != "" {
			res["connectivity"] = "失败"
			res["result"] = "待整改"
			res["error"] = errMsg
			allPass = false
			results = append(results, res)
			continue
		}
		seen[item.ID] = true
		billing := item.BillingMode
		if !validBillingMode(billing) {
			billing = "按Token"
		}
		version := item.Version
		if strings.TrimSpace(version) == "" {
			version = "v1.0"
		}
		capType := item.CapabilityType
		if strings.TrimSpace(capType) == "" {
			capType = "语言模型"
		}
		model := Model{
			ID: item.ID, Name: item.Name, Vendor: sp.Name, SupplierID: sp.ID,
			CapabilityType: capType, InputModality: "文本", OutputModality: "文本", Modality: "文本",
			ContextLen: "8K", Version: version, Endpoint: item.Endpoint, BillingMode: billing,
			Status: "公开上线", Tags: rawJSON([]string{"供应商批量接入"}), Grade: "C",
			DemoData: false, CreatedAt: time.Now().UTC(),
		}
		err := s.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&model).Error; err != nil {
				return err
			}
			return tx.Create(&ModelVersion{ID: newID("ver"), ModelID: model.ID, Version: version, Notes: "供应商批量接入", Status: model.Status, CreatedAt: time.Now().UTC()}).Error
		})
		if err != nil {
			res["connectivity"] = "失败"
			res["result"] = "待整改"
			res["error"] = "写入模型失败"
			allPass = false
		}
		results = append(results, res)
	}
	batchStatus := "通过"
	if !allPass {
		batchStatus = "部分失败"
	}
	batch := SupplierBatch{
		ID: newID("supbatch"), SupplierID: sp.ID, Status: batchStatus, Results: rawJSON(results), CreatedAt: time.Now().UTC(),
	}
	if err := s.db.Create(&batch).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "供应商管理", "批量接入模型", fmt.Sprintf("供应商 %s 批量接入 %d 个模型，结果 %s", sp.ID, len(req.Models), batchStatus), "通过", false)
	s.created(c, results)
}

// ---------- API Keys ----------

func apiKeyResponseMap(k ApiKey) gin.H {
	expires := any(nil)
	if k.ExpiresAt != nil {
		expires = k.ExpiresAt
	}
	lastCalled := any(nil)
	if k.LastCalledAt != nil {
		lastCalled = k.LastCalledAt
	}
	return gin.H{
		"id":             k.ID,
		"name":           k.Name,
		"appName":        k.AppName,
		"keyPrefix":      k.KeyPrefix,
		"scopeModels":    jsonStrings(k.ScopeModels),
		"scopeSuppliers": jsonStrings(k.ScopeSuppliers),
		"limitType":      k.LimitType,
		"limitValue":     k.LimitValue,
		"period":         k.Period,
		"status":         k.Status,
		"expiresAt":      expires,
		"lastCalledAt":   lastCalled,
		"owner":          k.OwnerUser,
		"createdAt":      k.CreatedAt,
		"demoData":       k.DemoData,
	}
}

func (s *Server) apiKeyOwnerGuard(c *gin.Context, k *ApiKey, action string) bool {
	role := c.GetString("role")
	if role == "platform_admin" || role == "ops" {
		return true
	}
	if role == "developer" && k.OwnerUser == actorDisplay("developer") {
		return true
	}
	s.audit(c, "密钥管理", action, fmt.Sprintf("越权操作调用密钥 %s（归属：%s）被拒绝", k.ID, k.OwnerUser), "拒绝", true)
	s.fail(c, 403, "FORBIDDEN", "应用开发者仅可操作本人应用的调用密钥", "已记录安全审计")
	return false
}

func (s *Server) handleListAPIKeys(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&ApiKey{})
	if c.GetString("role") == "developer" {
		q = q.Where("owner_user = ?", actorDisplay("developer"))
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR app_name LIKE ? OR owner_user LIKE ? OR id LIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []ApiKey
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	items := make([]gin.H, 0, len(list))
	for _, k := range list {
		items = append(items, apiKeyResponseMap(k))
	}
	s.ok(c, paginated(items, total, page, pageSize))
}

type apiKeyCreateReq struct {
	Name           string   `json:"name"`
	AppName        string   `json:"appName"`
	ScopeModels    []string `json:"scopeModels"`
	ScopeSuppliers []string `json:"scopeSuppliers"`
	LimitType      string   `json:"limitType"`
	LimitValue     int64    `json:"limitValue"`
	Period         string   `json:"period"`
	ExpiresAt      string   `json:"expiresAt"`
}

func (s *Server) handleCreateAPIKey(c *gin.Context) {
	var req apiKeyCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(req.Name) == "" {
		add("name", "密钥名称不能为空")
	}
	if strings.TrimSpace(req.AppName) == "" {
		add("appName", "所属应用不能为空")
	}
	if len(req.ScopeModels) == 0 {
		add("scopeModels", "模型范围不能为空")
	}
	if len(req.ScopeSuppliers) == 0 {
		add("scopeSuppliers", "供应商范围不能为空")
	}
	switch req.LimitType {
	case "token", "calls", "credits":
	default:
		add("limitType", "限额类型须为 token/calls/credits")
	}
	if req.LimitValue <= 0 {
		add("limitValue", "限额必须大于 0")
	}
	period := req.Period
	if period == "" {
		period = "day"
	}
	switch period {
	case "day", "month", "total":
	default:
		add("period", "周期须为 day/month/total")
	}
	var expiresAt *time.Time
	if strings.TrimSpace(req.ExpiresAt) != "" {
		t := parseTimeFlexible(req.ExpiresAt)
		if t == nil {
			add("expiresAt", "有效期时间格式错误")
		} else if !t.After(time.Now().UTC()) {
			add("expiresAt", "有效期必须晚于当前时间")
		} else {
			expiresAt = t
		}
	}
	if len(errs) > 0 {
		s.bad(c, "密钥参数校验失败", errs...)
		return
	}
	id := newID("ak")
	apiKey := "sk-moma-" + randomHex(16)
	signingSecret := "sksec-" + randomHex(16)
	row := ApiKey{
		ID:             id,
		Name:           strings.TrimSpace(req.Name),
		AppName:        strings.TrimSpace(req.AppName),
		KeyPrefix:      maskKeyPrefix(apiKey),
		KeyHash:        hashSecret("api-key", apiKey),
		SecretEnc:      encryptSecret(signingSecret),
		ScopeModels:    rawJSON(req.ScopeModels),
		ScopeSuppliers: rawJSON(req.ScopeSuppliers),
		LimitType:      req.LimitType,
		LimitValue:     req.LimitValue,
		Period:         period,
		Status:         "启用",
		ExpiresAt:      expiresAt,
		OwnerUser:      actorDisplay(c.GetString("role")),
		DemoData:       false,
		CreatedAt:      time.Now().UTC(),
	}
	if err := s.db.Create(&row).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "密钥管理", "创建调用密钥", fmt.Sprintf("创建调用密钥 %s（%s），限额 %s %d/%s", row.ID, row.Name, row.LimitType, row.LimitValue, row.Period), "通过", false)
	s.created(c, gin.H{
		"id":            row.ID,
		"name":          row.Name,
		"keyPrefix":     row.KeyPrefix,
		"apiKey":        apiKey,
		"signingSecret": signingSecret,
		"warning":       "完整密钥与签名密钥仅展示一次，请立即保存；停用后不可恢复，列表仅展示掩码",
	})
}

func (s *Server) handleGetAPIKey(c *gin.Context) {
	var k ApiKey
	if err := s.db.Where("id = ?", c.Param("id")).First(&k).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	if !s.apiKeyOwnerGuard(c, &k, "查看调用密钥") {
		return
	}
	s.ok(c, apiKeyResponseMap(k))
}

type apiKeyPatchReq struct {
	Name           *string   `json:"name"`
	ScopeModels    *[]string `json:"scopeModels"`
	ScopeSuppliers *[]string `json:"scopeSuppliers"`
	LimitType      *string   `json:"limitType"`
	LimitValue     *int64    `json:"limitValue"`
	Period         *string   `json:"period"`
	ExpiresAt      *string   `json:"expiresAt"`
}

func (s *Server) handlePatchAPIKey(c *gin.Context) {
	var k ApiKey
	if err := s.db.Where("id = ?", c.Param("id")).First(&k).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	if !s.apiKeyOwnerGuard(c, &k, "修改调用密钥") {
		return
	}
	if k.Status == "停用" {
		s.conflict(c, "已停用密钥不可修改，停用不可逆")
		return
	}
	var req apiKeyPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "密钥名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.ScopeModels != nil {
		updates["scope_models"] = rawJSON(*req.ScopeModels)
	}
	if req.ScopeSuppliers != nil {
		updates["scope_suppliers"] = rawJSON(*req.ScopeSuppliers)
	}
	if req.LimitType != nil {
		if *req.LimitType != "token" && *req.LimitType != "calls" && *req.LimitType != "credits" {
			s.bad(c, "限额类型不合法", FieldError{Field: "limitType", Message: "非法取值"})
			return
		}
		updates["limit_type"] = *req.LimitType
	}
	if req.LimitValue != nil {
		if *req.LimitValue <= 0 {
			s.bad(c, "限额必须大于 0", FieldError{Field: "limitValue", Message: "必须大于 0"})
			return
		}
		updates["limit_value"] = *req.LimitValue
	}
	if req.Period != nil {
		if *req.Period != "day" && *req.Period != "month" && *req.Period != "total" {
			s.bad(c, "周期不合法", FieldError{Field: "period", Message: "非法取值"})
			return
		}
		updates["period"] = *req.Period
	}
	if req.ExpiresAt != nil {
		if strings.TrimSpace(*req.ExpiresAt) == "" {
			updates["expires_at"] = nil
		} else if t := parseTimeFlexible(*req.ExpiresAt); t == nil {
			s.bad(c, "有效期时间格式错误", FieldError{Field: "expiresAt", Message: "格式错误"})
			return
		} else {
			updates["expires_at"] = t
		}
	}
	if len(updates) > 0 {
		if err := s.db.Model(&ApiKey{}).Where("id = ?", k.ID).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("id = ?", k.ID).First(&k).Error
	s.audit(c, "密钥管理", "更新密钥范围", fmt.Sprintf("更新调用密钥 %s 范围/限额", k.ID), "通过", false)
	s.ok(c, apiKeyResponseMap(k))
}

func (s *Server) handleDisableAPIKey(c *gin.Context) {
	var k ApiKey
	if err := s.db.Where("id = ?", c.Param("id")).First(&k).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	if !s.apiKeyOwnerGuard(c, &k, "停用调用密钥") {
		return
	}
	if k.Status != "停用" {
		now := time.Now().UTC()
		if err := s.db.Model(&ApiKey{}).Where("id = ?", k.ID).Updates(map[string]any{"status": "停用", "disabled_at": now}).Error; err != nil {
			apiErr(c, err)
			return
		}
		_ = s.db.Where("id = ?", k.ID).First(&k).Error
		s.audit(c, "密钥管理", "停用密钥", fmt.Sprintf("停用调用密钥 %s（不可逆）", k.ID), "通过", false)
	}
	s.ok(c, apiKeyResponseMap(k))
}

func (s *Server) handleEnableAPIKey(c *gin.Context) {
	var k ApiKey
	if err := s.db.Where("id = ?", c.Param("id")).First(&k).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	if !s.apiKeyOwnerGuard(c, &k, "启用调用密钥") {
		return
	}
	if k.Status == "停用" {
		s.audit(c, "密钥管理", "启用密钥", fmt.Sprintf("尝试重新启用已停用密钥 %s 被拒绝", k.ID), "拒绝", false)
		s.conflict(c, "停用不可逆，无法重新启用；如需调用请新建调用密钥")
		return
	}
	s.ok(c, apiKeyResponseMap(k))
}

func (s *Server) handleRotateAPIKey(c *gin.Context) {
	var k ApiKey
	if err := s.db.Where("id = ?", c.Param("id")).First(&k).Error; err != nil {
		s.notFound(c, "调用密钥不存在")
		return
	}
	if !s.apiKeyOwnerGuard(c, &k, "轮换调用密钥") {
		return
	}
	if k.Status == "停用" {
		s.conflict(c, "已停用密钥不可轮换")
		return
	}
	apiKey := "sk-moma-" + randomHex(16)
	signingSecret := "sksec-" + randomHex(16)
	updates := map[string]any{
		"key_prefix": maskKeyPrefix(apiKey),
		"key_hash":   hashSecret("api-key", apiKey),
		"secret_enc": encryptSecret(signingSecret),
	}
	if err := s.db.Model(&ApiKey{}).Where("id = ?", k.ID).Updates(updates).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", k.ID).First(&k).Error
	s.audit(c, "密钥管理", "轮换密钥", fmt.Sprintf("轮换调用密钥 %s，完整值仅展示一次", k.ID), "通过", false)
	s.ok(c, gin.H{
		"id":            k.ID,
		"name":          k.Name,
		"keyPrefix":     k.KeyPrefix,
		"apiKey":        apiKey,
		"signingSecret": signingSecret,
		"warning":       "新完整密钥仅展示一次，旧签名密钥立即失效",
	})
}

// ---------- Routing preferences ----------

func routePrefResponse(p RoutePreference) gin.H {
	return gin.H{
		"id":                    p.ID,
		"name":                  p.Name,
		"isDefault":             p.IsDefault,
		"defaultModel":          p.DefaultModel,
		"fallbackModel":         p.FallbackModel,
		"strategy":              p.Strategy,
		"providerSort":          p.ProviderSort,
		"paramOverrideDisabled": p.ParamOverrideDisabled,
		"cacheEnabled":          p.CacheEnabled,
		"zdrOnly":               p.ZDROnly,
		"distillOnly":           p.DistillOnly,
		"contentSafety":         p.ContentSafety,
		"whitelistMode":         p.WhitelistMode,
		"whitelist":             jsonStrings(p.Whitelist),
		"blacklist":             jsonStrings(p.Blacklist),
		"updatedBy":             p.UpdatedBy,
	}
}

func (s *Server) loadDefaultRoutePreference() (RoutePreference, error) {
	var p RoutePreference
	err := s.db.Where("id = ?", "rp-default").First(&p).Error
	if err == nil {
		return p, nil
	}
	if err != gorm.ErrRecordNotFound {
		return p, err
	}
	p = RoutePreference{
		ID:            "rp-default",
		Name:          "默认均衡路由",
		IsDefault:     true,
		DefaultModel:  "moma-agri-72b",
		FallbackModel: "agri-crop-13b",
		Strategy:      "均衡",
		ProviderSort:  "延迟优先",
		CacheEnabled:  true,
		ContentSafety: true,
		ZDROnly:       true,
		WhitelistMode: "white",
		Whitelist:     rawJSON([]string{"cmcc-self", "agri-tech"}),
		Blacklist:     rawJSON([]string{}),
		UpdatedBy:     "系统",
		CreatedAt:     time.Now().UTC(),
		UpdatedAt:     time.Now().UTC(),
	}
	if err := s.db.Create(&p).Error; err != nil {
		return p, err
	}
	return p, nil
}

func (s *Server) handleGetRoutingPreferences(c *gin.Context) {
	p, err := s.loadDefaultRoutePreference()
	if err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, routePrefResponse(p))
}

type routePrefReq struct {
	Name                  string   `json:"name"`
	IsDefault             *bool    `json:"isDefault"`
	DefaultModel          string   `json:"defaultModel"`
	FallbackModel         string   `json:"fallbackModel"`
	Strategy              string   `json:"strategy"`
	ProviderSort          string   `json:"providerSort"`
	ParamOverrideDisabled bool     `json:"paramOverrideDisabled"`
	CacheEnabled          bool     `json:"cacheEnabled"`
	ZDROnly               bool     `json:"zdrOnly"`
	DistillOnly           bool     `json:"distillOnly"`
	ContentSafety         bool     `json:"contentSafety"`
	WhitelistMode         string   `json:"whitelistMode"`
	Whitelist             []string `json:"whitelist"`
	Blacklist             []string `json:"blacklist"`
}

func (s *Server) handlePutRoutingPreferences(c *gin.Context) {
	var req routePrefReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(req.DefaultModel) == "" {
		add("defaultModel", "默认模型不能为空")
	} else {
		var cnt int64
		_ = s.db.Model(&Model{}).Where("id = ?", req.DefaultModel).Count(&cnt).Error
		if cnt == 0 {
			add("defaultModel", "默认模型不存在")
		}
	}
	if strings.TrimSpace(req.FallbackModel) != "" {
		var cnt int64
		_ = s.db.Model(&Model{}).Where("id = ?", req.FallbackModel).Count(&cnt).Error
		if cnt == 0 {
			add("fallbackModel", "兜底模型不存在")
		}
	}
	switch req.Strategy {
	case "均衡", "成本优先", "效果优先":
	default:
		add("strategy", "路由策略须为 均衡/成本优先/效果优先")
	}
	switch req.ProviderSort {
	case "延迟优先", "价格优先", "吞吐优先", "平衡":
	default:
		add("providerSort", "供应商排序须为 延迟优先/价格优先/吞吐优先/平衡")
	}
	switch req.WhitelistMode {
	case "none", "white", "black", "force_white":
	default:
		add("whitelistMode", "白名单模式不合法")
	}
	if req.WhitelistMode == "force_white" && len(nonEmptyStrings(req.Whitelist)) == 0 {
		add("whitelist", "强制白名单模式必须配置至少一个供应商")
	}
	if req.WhitelistMode == "black" && len(nonEmptyStrings(req.Blacklist)) == 0 && len(nonEmptyStrings(req.Whitelist)) == 0 {
		// 允许为空，但避免无意义配置
	}
	if len(errs) > 0 {
		s.bad(c, "路由偏好校验失败", errs...)
		return
	}
	p, err := s.loadDefaultRoutePreference()
	if err != nil {
		apiErr(c, err)
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = p.Name
		if name == "" {
			name = "默认均衡路由"
		}
	}
	isDefault := p.IsDefault
	if req.IsDefault != nil {
		isDefault = *req.IsDefault
	}
	if strings.TrimSpace(req.FallbackModel) == "" && p.FallbackModel != "" {
		req.FallbackModel = p.FallbackModel
	}
	updates := map[string]any{
		"name":                    name,
		"is_default":              isDefault,
		"default_model":           req.DefaultModel,
		"fallback_model":          req.FallbackModel,
		"strategy":                req.Strategy,
		"provider_sort":           req.ProviderSort,
		"param_override_disabled": req.ParamOverrideDisabled,
		"cache_enabled":           req.CacheEnabled,
		"zdr_only":                req.ZDROnly,
		"distill_only":            req.DistillOnly,
		"content_safety":          req.ContentSafety,
		"whitelist_mode":          req.WhitelistMode,
		"whitelist":               rawJSON(nonEmptyStrings(req.Whitelist)),
		"blacklist":               rawJSON(nonEmptyStrings(req.Blacklist)),
		"updated_by":              actorDisplay(c.GetString("role")),
		"updated_at":              time.Now().UTC(),
	}
	if err := s.db.Model(&RoutePreference{}).Where("id = ?", p.ID).Updates(updates).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", p.ID).First(&p).Error
	s.audit(c, "全局路由", "保存路由偏好", fmt.Sprintf("保存路由偏好：策略 %s，默认模型 %s，白名单模式 %s", p.Strategy, p.DefaultModel, p.WhitelistMode), "通过", false)
	s.ok(c, routePrefResponse(p))
}

func nonEmptyStrings(in []string) []string {
	out := make([]string, 0, len(in))
	for _, v := range in {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// ---------- Intents ----------

func intentResponse(i Intent) gin.H {
	return gin.H{
		"code":             i.Code,
		"name":             i.Name,
		"description":      i.Description,
		"targetCapability": i.TargetCapability,
		"backupCapability": i.BackupCapability,
		"enabled":          i.Enabled,
	}
}

func (s *Server) handleListIntents(c *gin.Context) {
	var list []Intent
	if err := s.db.Order("code asc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, i := range list {
		out = append(out, intentResponse(i))
	}
	s.ok(c, out)
}

type intentReq struct {
	Code             string `json:"code"`
	Name             string `json:"name"`
	Description      string `json:"description"`
	TargetCapability string `json:"targetCapability"`
	BackupCapability string `json:"backupCapability"`
	Enabled          *bool  `json:"enabled"`
}

var intentCodePattern = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

func (s *Server) handleCreateIntent(c *gin.Context) {
	var req intentReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(req.Code) == "" {
		add("code", "分类编码不能为空")
	} else if !intentCodePattern.MatchString(req.Code) {
		add("code", "分类编码仅允许字母、数字、下划线和连字符")
	}
	if strings.TrimSpace(req.Name) == "" {
		add("name", "分类名称不能为空")
	}
	if strings.TrimSpace(req.Description) == "" {
		add("description", "分类说明不能为空")
	}
	if strings.TrimSpace(req.TargetCapability) == "" {
		add("targetCapability", "目标能力不能为空")
	}
	if strings.TrimSpace(req.BackupCapability) == "" {
		add("backupCapability", "备选能力不能为空")
	}
	if len(errs) > 0 {
		s.bad(c, "意图分类校验失败", errs...)
		return
	}
	var cnt int64
	_ = s.db.Model(&Intent{}).Where("code = ?", req.Code).Count(&cnt).Error
	if cnt > 0 {
		s.conflict(c, "意图分类编码已存在")
		return
	}
	enabled := true
	if req.Enabled != nil {
		enabled = *req.Enabled
	}
	in := Intent{
		Code: req.Code, Name: req.Name, Description: req.Description,
		TargetCapability: req.TargetCapability, BackupCapability: req.BackupCapability,
		Enabled: enabled, CreatedAt: time.Now().UTC(), UpdatedAt: time.Now().UTC(),
	}
	if err := s.db.Create(&in).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "模型实时感知", "新增意图分类", fmt.Sprintf("新增意图分类 %s（%s）", in.Code, in.Name), "通过", false)
	s.created(c, intentResponse(in))
}

func (s *Server) handlePatchIntent(c *gin.Context) {
	code := c.Param("code")
	var in Intent
	if err := s.db.Where("code = ?", code).First(&in).Error; err != nil {
		s.notFound(c, "意图分类不存在")
		return
	}
	var req intentReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	if req.Code != "" && req.Code != code {
		s.bad(c, "不允许修改分类编码", FieldError{Field: "code", Message: "分类编码不可修改"})
		return
	}
	updates := map[string]any{}
	if req.Name != "" {
		updates["name"] = req.Name
	}
	if req.Description != "" {
		updates["description"] = req.Description
	}
	if req.TargetCapability != "" {
		updates["target_capability"] = req.TargetCapability
	}
	if req.BackupCapability != "" {
		updates["backup_capability"] = req.BackupCapability
	}
	if req.Enabled != nil {
		updates["enabled"] = *req.Enabled
	}
	if len(updates) > 0 {
		updates["updated_at"] = time.Now().UTC()
		if err := s.db.Model(&Intent{}).Where("code = ?", code).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("code = ?", code).First(&in).Error
	s.audit(c, "模型实时感知", "编辑意图分类", fmt.Sprintf("编辑意图分类 %s", code), "通过", false)
	s.ok(c, intentResponse(in))
}

func (s *Server) handleToggleIntent(c *gin.Context) {
	code := c.Param("code")
	var in Intent
	if err := s.db.Where("code = ?", code).First(&in).Error; err != nil {
		s.notFound(c, "意图分类不存在")
		return
	}
	in.Enabled = !in.Enabled
	if err := s.db.Model(&Intent{}).Where("code = ?", code).Updates(map[string]any{"enabled": in.Enabled, "updated_at": time.Now().UTC()}).Error; err != nil {
		apiErr(c, err)
		return
	}
	status := "停用"
	if in.Enabled {
		status = "启用"
	}
	s.audit(c, "模型实时感知", "启停意图分类", fmt.Sprintf("意图分类 %s 已%s", code, status), "通过", false)
	s.ok(c, intentResponse(in))
}

// ---------- Usage ----------

func (s *Server) developerAPIKeyIDs() []string {
	var keys []ApiKey
	_ = s.db.Where("owner_user = ?", actorDisplay("developer")).Find(&keys).Error
	ids := make([]string, 0, len(keys))
	for _, k := range keys {
		ids = append(ids, k.ID)
	}
	return ids
}

func (s *Server) developerAPIKeyPrefixes() []string {
	var keys []ApiKey
	_ = s.db.Where("owner_user = ?", actorDisplay("developer")).Find(&keys).Error
	prefixes := make([]string, 0, len(keys))
	for _, k := range keys {
		if k.KeyPrefix != "" {
			prefixes = append(prefixes, k.KeyPrefix)
		}
	}
	return prefixes
}

func (s *Server) handleUsageStats(c *gin.Context) {
	rangeKey := c.DefaultQuery("range", "7d")
	days, ok := rangeDays(rangeKey)
	if !ok {
		s.bad(c, "range 仅支持 7d、30d、1y", FieldError{Field: "range", Message: "非法时间范围"})
		return
	}
	start := time.Now().UTC().AddDate(0, 0, -(days - 1))
	if c.GetString("role") == "developer" {
		prefixes := s.developerAPIKeyPrefixes()
		var logs []CallLog
		if len(prefixes) > 0 {
			_ = s.db.Where("key_id IN ? AND occurred_at >= ?", prefixes, start).Order("occurred_at desc").Find(&logs).Error
		}
		var calls, tokens int64
		var credits float64
		modelCalls := map[string]int64{}
		dayTokens := map[string]int64{}
		recent := make([]gin.H, 0, len(logs))
		for _, l := range logs {
			calls++
			tokens += l.TotalTokens
			credits += l.Credits
			modelCalls[l.ModelID]++
			day := l.OccurredAt.UTC().Format("2006-01-02")
			dayTokens[day] += l.TotalTokens
			if len(recent) < 10 {
				recent = append(recent, gin.H{"time": l.OccurredAt.UTC().Format("2006-01-02 15:04:05"), "key": l.KeyID, "model": l.ModelID, "ttftMs": l.TTFTMs, "tps": l.TPS, "tokens": l.TotalTokens, "credits": round2(l.Credits), "status": l.Status})
			}
		}
		modelShare := make([]gin.H, 0, len(modelCalls))
		for model, n := range modelCalls {
			modelShare = append(modelShare, gin.H{"model": model, "calls": n})
		}
		trend := make([]gin.H, 0, len(dayTokens))
		for day, n := range dayTokens {
			trend = append(trend, gin.H{"day": day, "tokens": n})
		}
		sort.Slice(trend, func(i, j int) bool { return fmt.Sprint(trend[i]["day"]) < fmt.Sprint(trend[j]["day"]) })
		s.ok(c, gin.H{"range": rangeKey, "balance": 0.0, "calls": calls, "inputTokens": tokens, "outputTokens": 0, "images": 0, "videos": 0, "trend": trend, "modelShare": modelShare, "supplierRanking": []gin.H{}, "recentLogs": recent, "demoData": true})
		return
	}
	var stats []UsageStat
	_ = s.db.Where("day >= ?", start.Format("2006-01-02")).Order("day asc").Find(&stats).Error
	if len(stats) == 0 {
		_ = s.db.Order("day asc").Find(&stats).Error
	}
	var calls, inputTokens, outputTokens, images, videos int64
	var credits float64
	modelCalls := map[string]int64{}
	supplierCredits := map[string]float64{}
	dayTokens := map[string]int64{}
	dayOrder := []string{}
	for _, st := range stats {
		calls += st.Calls
		inputTokens += st.InputTokens
		outputTokens += st.OutputTokens
		images += st.Images
		videos += st.Videos
		credits += st.Credits
		modelCalls[st.ModelID] += st.Calls
		supplierCredits[st.SupplierID] += st.Credits
		label := st.Day
		if rangeKey == "1y" && len(st.Day) >= 7 {
			label = st.Day[:7]
		}
		if _, exists := dayTokens[label]; !exists {
			dayOrder = append(dayOrder, label)
		}
		dayTokens[label] += st.InputTokens + st.OutputTokens
	}
	sort.Strings(dayOrder)
	trend := make([]gin.H, 0, len(dayOrder))
	for _, d := range dayOrder {
		trend = append(trend, gin.H{"day": d, "tokens": dayTokens[d]})
	}
	type mc struct {
		model string
		calls int64
	}
	mcList := make([]mc, 0, len(modelCalls))
	for k, v := range modelCalls {
		mcList = append(mcList, mc{k, v})
	}
	sort.Slice(mcList, func(i, j int) bool { return mcList[i].calls > mcList[j].calls })
	if len(mcList) > 5 {
		mcList = mcList[:5]
	}
	modelShare := make([]gin.H, 0, len(mcList))
	for _, x := range mcList {
		modelShare = append(modelShare, gin.H{"model": x.model, "calls": x.calls})
	}
	var suppliers []Supplier
	_ = s.db.Find(&suppliers).Error
	supName := map[string]string{}
	for _, sp := range suppliers {
		supName[sp.ID] = sp.Name
	}
	type sc struct {
		name    string
		credits float64
	}
	scList := make([]sc, 0, len(supplierCredits))
	for id, credits := range supplierCredits {
		name := supName[id]
		if name == "" {
			name = id
		}
		scList = append(scList, sc{name, credits})
	}
	sort.Slice(scList, func(i, j int) bool { return scList[i].credits > scList[j].credits })
	supplierRanking := make([]gin.H, 0, len(scList))
	for _, x := range scList {
		supplierRanking = append(supplierRanking, gin.H{"supplier": x.name, "credits": round2(x.credits)})
	}
	var logs []CallLog
	_ = s.db.Order("occurred_at desc").Limit(10).Find(&logs).Error
	recent := make([]gin.H, 0, len(logs))
	for _, l := range logs {
		recent = append(recent, gin.H{
			"time":    l.OccurredAt.UTC().Format("2006-01-02 15:04:05"),
			"key":     l.KeyID,
			"model":   l.ModelID,
			"ttftMs":  l.TTFTMs,
			"tps":     l.TPS,
			"tokens":  l.TotalTokens,
			"credits": round2(l.Credits),
			"status":  l.Status,
		})
	}
	balance := 1280000.0 - round2(credits)
	if balance < 0 {
		balance = 0
	}
	s.ok(c, gin.H{
		"range":           rangeKey,
		"balance":         round2(balance),
		"calls":           calls,
		"inputTokens":     inputTokens,
		"outputTokens":    outputTokens,
		"images":          images,
		"videos":          videos,
		"trend":           trend,
		"modelShare":      modelShare,
		"supplierRanking": supplierRanking,
		"recentLogs":      recent,
		"demoData":        true,
	})
}

func (s *Server) handleUsageExport(c *gin.Context) {
	rangeKey := c.DefaultQuery("range", "7d")
	days, ok := rangeDays(rangeKey)
	if !ok {
		s.bad(c, "range 仅支持 7d、30d、1y", FieldError{Field: "range", Message: "非法时间范围"})
		return
	}
	start := time.Now().UTC().AddDate(0, 0, -(days - 1))
	var logs []CallLog
	if c.GetString("role") == "developer" {
		prefixes := s.developerAPIKeyPrefixes()
		if len(prefixes) > 0 {
			_ = s.db.Where("occurred_at >= ? AND key_id IN ?", start, prefixes).Order("occurred_at desc").Limit(5000).Find(&logs).Error
		}
	} else {
		_ = s.db.Where("occurred_at >= ?", start).Order("occurred_at desc").Limit(5000).Find(&logs).Error
		if len(logs) == 0 {
			_ = s.db.Order("occurred_at desc").Limit(500).Find(&logs).Error
		}
	}
	buf := &bytes.Buffer{}
	buf.WriteString("\xef\xbb\xbf")
	w := csv.NewWriter(buf)
	_ = w.Write([]string{"时间", "密钥(掩码)", "模型ID", "TTFT(ms)", "TPS", "Token", "积分", "状态"})
	for _, l := range logs {
		_ = w.Write([]string{
			l.OccurredAt.UTC().Format("2006-01-02 15:04:05"),
			l.KeyID,
			l.ModelID,
			fmt.Sprintf("%d", l.TTFTMs),
			fmt.Sprintf("%.2f", l.TPS),
			fmt.Sprintf("%d", l.TotalTokens),
			fmt.Sprintf("%.4f", l.Credits),
			l.Status,
		})
	}
	w.Flush()
	s.audit(c, "使用统计", "导出调用明细", fmt.Sprintf("导出调用明细 CSV，范围 %s", rangeKey), "通过", false)
	c.Header("Content-Disposition", fmt.Sprintf("attachment; filename=\"moma-usage-%s.csv\"", rangeKey))
	c.Data(http.StatusOK, "text/csv; charset=utf-8", buf.Bytes())
}
