package app

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (s *Server) handleListRoles(c *gin.Context) {
	var list []Role
	if err := s.db.Order("level desc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	out := make([]gin.H, 0, len(list))
	for _, r := range list {
		var menus any = nil
		if len(r.Menus) > 0 && string(r.Menus) != "null" {
			var arr []string
			if err := jsonUnmarshal(r.Menus, &arr); err == nil {
				menus = arr
			}
		}
		out = append(out, gin.H{
			"code":        r.Code,
			"name":        r.Name,
			"level":       r.Level,
			"description": r.Description,
			"menus":       menus,
		})
	}
	s.ok(c, out)
}

func (s *Server) handlePermissions(c *gin.Context) {
	var rows []RolePermission
	if err := s.db.Order("sort asc").Find(&rows).Error; err != nil {
		apiErr(c, err)
		return
	}
	order := []string{}
	byCap := map[string]map[string]string{}
	for _, rp := range rows {
		if _, ok := byCap[rp.Capability]; !ok {
			byCap[rp.Capability] = map[string]string{}
			order = append(order, rp.Capability)
		}
		byCap[rp.Capability][rp.RoleCode] = rp.Permission
	}
	outRows := make([]gin.H, 0, len(order))
	for _, capName := range order {
		m := byCap[capName]
		outRows = append(outRows, gin.H{
			"capability":     capName,
			"platform_admin": m["platform_admin"],
			"ops":            m["ops"],
			"developer":      m["developer"],
			"guest":          m["guest"],
		})
	}
	s.ok(c, gin.H{
		"roles": []string{"平台管理员", "运营人员", "应用开发者", "访客"},
		"rows":  outRows,
	})
}

// ---------- Orgs ----------

func (s *Server) handleListOrgs(c *gin.Context) {
	var list []Org
	if err := s.db.Order("created_at asc").Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, list)
}

type orgCreateReq struct {
	Name        string `json:"name"`
	ParentID    string `json:"parentId"`
	Type        string `json:"type"`
	AdminUser   string `json:"adminUser"`
	QuotaModels int    `json:"quotaModels"`
	QuotaTokens int64  `json:"quotaTokens"`
}

func nextOrgLevel(parentLevel string) string {
	switch parentLevel {
	case "L6":
		return "L4"
	case "L4":
		return "L3"
	case "L3":
		return "L2"
	case "L2":
		return "L1"
	default:
		return "L2"
	}
}

func (s *Server) handleCreateOrg(c *gin.Context) {
	var req orgCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "组织名称不能为空"})
	}
	if strings.TrimSpace(req.ParentID) == "" {
		errs = append(errs, FieldError{Field: "parentId", Message: "上级组织不能为空"})
	}
	if strings.TrimSpace(req.AdminUser) == "" {
		errs = append(errs, FieldError{Field: "adminUser", Message: "管理员不能为空"})
	}
	orgType := strings.TrimSpace(req.Type)
	if orgType == "" {
		orgType = "子企业"
	}
	if orgType != "集团总部" && orgType != "核心业务板块" && orgType != "子企业" {
		errs = append(errs, FieldError{Field: "type", Message: "组织类型须为 集团总部/核心业务板块/子企业"})
	}
	if req.QuotaModels < 0 {
		errs = append(errs, FieldError{Field: "quotaModels", Message: "模型配额不能为负数"})
	}
	if req.QuotaTokens < 0 {
		errs = append(errs, FieldError{Field: "quotaTokens", Message: "Token 配额不能为负数"})
	}
	var parent Org
	if strings.TrimSpace(req.ParentID) != "" {
		if err := s.db.Where("id = ?", req.ParentID).First(&parent).Error; err != nil {
			errs = append(errs, FieldError{Field: "parentId", Message: "上级组织不存在"})
		}
	}
	if len(errs) > 0 {
		s.bad(c, "组织创建校验失败", errs...)
		return
	}
	var dup int64
	_ = s.db.Model(&Org{}).Where("name = ? AND parent_id = ?", strings.TrimSpace(req.Name), req.ParentID).Count(&dup).Error
	if dup > 0 {
		s.conflict(c, "同一上级组织下已存在同名组织")
		return
	}
	pid := strings.TrimSpace(req.ParentID)
	now := time.Now().UTC()
	org := Org{
		ID: newID("org"), ParentID: &pid, Name: strings.TrimSpace(req.Name), Type: orgType,
		AdminUser: strings.TrimSpace(req.AdminUser), Members: 0, AuthorizedModels: req.QuotaModels,
		QuotaModels: req.QuotaModels, QuotaTokens: req.QuotaTokens, Level: nextOrgLevel(parent.Level),
		CreatedAt: now, UpdatedAt: now,
	}
	if err := s.db.Create(&org).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "系统管理", "创建组织", fmt.Sprintf("创建组织 %s（%s），上级 %s", org.ID, org.Name, pid), "通过", false)
	s.created(c, org)
}

type orgPatchReq struct {
	Name        *string `json:"name"`
	AdminUser   *string `json:"adminUser"`
	Type        *string `json:"type"`
	QuotaModels *int    `json:"quotaModels"`
	QuotaTokens *int64  `json:"quotaTokens"`
}

func (s *Server) handlePatchOrg(c *gin.Context) {
	var org Org
	if err := s.db.Where("id = ?", c.Param("id")).First(&org).Error; err != nil {
		s.notFound(c, "组织不存在")
		return
	}
	var req orgPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "组织名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.AdminUser != nil {
		updates["admin_user"] = strings.TrimSpace(*req.AdminUser)
	}
	if req.Type != nil {
		if *req.Type != "集团总部" && *req.Type != "核心业务板块" && *req.Type != "子企业" {
			s.bad(c, "组织类型不合法", FieldError{Field: "type", Message: "类型不合法"})
			return
		}
		updates["type"] = *req.Type
	}
	if req.QuotaModels != nil {
		if *req.QuotaModels < 0 {
			s.bad(c, "模型配额不能为负数", FieldError{Field: "quotaModels", Message: "不能为负数"})
			return
		}
		updates["quota_models"] = *req.QuotaModels
		updates["authorized_models"] = *req.QuotaModels
	}
	if req.QuotaTokens != nil {
		if *req.QuotaTokens < 0 {
			s.bad(c, "Token 配额不能为负数", FieldError{Field: "quotaTokens", Message: "不能为负数"})
			return
		}
		updates["quota_tokens"] = *req.QuotaTokens
	}
	if len(updates) > 0 {
		updates["updated_at"] = time.Now().UTC()
		if err := s.db.Model(&Org{}).Where("id = ?", org.ID).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("id = ?", org.ID).First(&org).Error
	s.audit(c, "系统管理", "更新组织配额", fmt.Sprintf("更新组织 %s（%s）", org.ID, org.Name), "通过", false)
	s.ok(c, org)
}

// ---------- Members ----------

func (s *Server) handleListMembers(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&Member{})
	if orgID := strings.TrimSpace(c.Query("orgId")); orgID != "" {
		q = q.Where("org_id = ?", orgID)
	}
	if role := strings.TrimSpace(c.Query("role")); role != "" {
		if code, ok := roleCodeByName[role]; ok {
			role = roleNameByCode[code]
		}
		q = q.Where("role = ?", role)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("username LIKE ? OR display_name LIKE ? OR role LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []Member
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].ModelScope = ensureArrayJSON(list[i].ModelScope)
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type memberPatchReq struct {
	Role       *string   `json:"role"`
	UsageLevel *string   `json:"usageLevel"`
	ModelScope *[]string `json:"modelScope"`
	OrgID      *string   `json:"orgId"`
	Status     *string   `json:"status"`
}

func (s *Server) handlePatchMember(c *gin.Context) {
	var m Member
	if err := s.db.Where("id = ?", c.Param("id")).First(&m).Error; err != nil {
		s.notFound(c, "成员不存在")
		return
	}
	var req memberPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Role != nil {
		raw := strings.TrimSpace(*req.Role)
		if code, ok := roleCodeByName[raw]; ok {
			updates["role"] = roleNameByCode[code]
		} else {
			s.bad(c, "角色不合法", FieldError{Field: "role", Message: "角色须为平台管理员/运营人员/应用开发者/访客"})
			return
		}
	}
	if req.UsageLevel != nil {
		lvl := strings.TrimSpace(*req.UsageLevel)
		switch lvl {
		case "L1", "L2", "L3", "L4", "L5", "L6":
			updates["usage_level"] = lvl
		default:
			s.bad(c, "用量等级不合法", FieldError{Field: "usageLevel", Message: "等级须为 L1-L6"})
			return
		}
	}
	if req.ModelScope != nil {
		updates["model_scope"] = rawJSON(*req.ModelScope)
	}
	if req.OrgID != nil {
		var cnt int64
		_ = s.db.Model(&Org{}).Where("id = ?", *req.OrgID).Count(&cnt).Error
		if cnt == 0 {
			s.bad(c, "组织不存在", FieldError{Field: "orgId", Message: "组织不存在"})
			return
		}
		updates["org_id"] = *req.OrgID
	}
	if req.Status != nil {
		if *req.Status != "启用" && *req.Status != "停用" {
			s.bad(c, "状态不合法", FieldError{Field: "status", Message: "状态须为 启用/停用"})
			return
		}
		updates["status"] = *req.Status
	}
	if len(updates) > 0 {
		updates["updated_at"] = time.Now().UTC()
		if err := s.db.Model(&Member{}).Where("id = ?", m.ID).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("id = ?", m.ID).First(&m).Error
	m.ModelScope = ensureArrayJSON(m.ModelScope)
	s.audit(c, "系统管理", "配置成员权限", fmt.Sprintf("配置成员 %s（%s）角色=%s 等级=%s", m.ID, m.DisplayName, m.Role, m.UsageLevel), "通过", false)
	s.ok(c, m)
}

// ---------- Approvals ----------

func (s *Server) handleListApprovals(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&Approval{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if orgID := strings.TrimSpace(c.Query("orgId")); orgID != "" {
		q = q.Where("org_id = ?", orgID)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("scope LIKE ? OR reason LIKE ? OR applicant LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []Approval
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type approvalCreateReq struct {
	OrgID      string `json:"orgId"`
	Scope      string `json:"scope"`
	Reason     string `json:"reason"`
	ExpectedAt string `json:"expectedAt"`
}

func (s *Server) handleCreateApproval(c *gin.Context) {
	var req approvalCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Scope) == "" {
		errs = append(errs, FieldError{Field: "scope", Message: "权限范围不能为空"})
	}
	if strings.TrimSpace(req.Reason) == "" {
		errs = append(errs, FieldError{Field: "reason", Message: "申请用途不能为空"})
	}
	orgID := strings.TrimSpace(req.OrgID)
	if orgID != "" {
		var cnt int64
		_ = s.db.Model(&Org{}).Where("id = ?", orgID).Count(&cnt).Error
		if cnt == 0 {
			errs = append(errs, FieldError{Field: "orgId", Message: "组织不存在"})
		}
	}
	if len(errs) > 0 {
		s.bad(c, "权限申请校验失败", errs...)
		return
	}
	now := time.Now().UTC()
	appr := Approval{
		ID: newID("appr"), Applicant: actorUsername(c.GetString("role")), OrgID: orgID,
		Scope: strings.TrimSpace(req.Scope), Reason: strings.TrimSpace(req.Reason), ExpectedAt: req.ExpectedAt,
		Status: "待审批", CreatedAt: now,
	}
	if err := s.db.Create(&appr).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "审批管理", "提交权限申请", fmt.Sprintf("提交权限申请 %s：%s", appr.ID, appr.Scope), "通过", false)
	s.created(c, appr)
}

type approvalDecideReq struct {
	Decision string `json:"decision"`
	Comment  string `json:"comment"`
}

func (s *Server) handleDecideApproval(c *gin.Context) {
	var appr Approval
	if err := s.db.Where("id = ?", c.Param("id")).First(&appr).Error; err != nil {
		s.notFound(c, "审批申请不存在")
		return
	}
	var req approvalDecideReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if req.Decision != "approve" && req.Decision != "reject" {
		errs = append(errs, FieldError{Field: "decision", Message: "审批决定须为 approve/reject"})
	}
	if req.Decision == "reject" && strings.TrimSpace(req.Comment) == "" {
		errs = append(errs, FieldError{Field: "comment", Message: "驳回必须填写原因"})
	}
	if len(errs) > 0 {
		s.bad(c, "审批决定校验失败", errs...)
		return
	}
	if appr.Status != "待审批" {
		s.audit(c, "审批管理", "审批决定", fmt.Sprintf("审批 %s 已结束，拒绝修改结果", appr.ID), "拒绝", false)
		s.conflict(c, "审批结果已确定，不可修改")
		return
	}
	now := time.Now().UTC()
	status := "已通过"
	if req.Decision == "reject" {
		status = "已驳回"
	}
	if err := s.db.Model(&Approval{}).Where("id = ?", appr.ID).Updates(map[string]any{
		"status": status, "reviewer": actorDisplay(c.GetString("role")), "comment": strings.TrimSpace(req.Comment), "decided_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", appr.ID).First(&appr).Error
	action := "审批通过"
	if status == "已驳回" {
		action = "审批驳回"
	}
	s.audit(c, "审批管理", action, fmt.Sprintf("审批 %s：%s，意见：%s", appr.ID, status, appr.Comment), "通过", false)
	s.ok(c, appr)
}

// ---------- Audit ----------

func (s *Server) handleListAudit(c *gin.Context) {
	s.listAuditWithFilter(c, false)
}

func (s *Server) handleListSecurityEvents(c *gin.Context) {
	s.listAuditWithFilter(c, true)
}

func (s *Server) listAuditWithFilter(c *gin.Context, forceSecurity bool) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&AuditEvent{})
	if forceSecurity {
		q = q.Where("security = ?", true)
	} else if sec, ok := parseBoolQuery(c.Query("security")); ok {
		q = q.Where("security = ?", sec)
	}
	if module := strings.TrimSpace(c.Query("module")); module != "" {
		q = q.Where("module LIKE ?", "%"+module+"%")
	}
	if role := strings.TrimSpace(c.Query("role")); role != "" {
		if code, ok := roleCodeByName[role]; ok {
			role = code
		}
		q = q.Where("role = ?", role)
	}
	if result := strings.TrimSpace(c.Query("result")); result != "" {
		q = q.Where("result = ?", result)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("action LIKE ? OR content LIKE ? OR actor LIKE ? OR request_id LIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []AuditEvent
	if err := q.Order("occurred_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

// ---------- AI runs ----------

func (s *Server) handleListAIRuns(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&AIRun{})
	if kind := strings.TrimSpace(c.Query("kind")); kind != "" {
		q = q.Where("kind = ?", kind)
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if degraded, ok := parseBoolQuery(c.Query("degraded")); ok {
		q = q.Where("degraded = ?", degraded)
	}
	if modelName := strings.TrimSpace(firstQuery(c, "model", "modelReturned", "modelId")); modelName != "" {
		like := "%" + modelName + "%"
		q = q.Where("model_requested LIKE ? OR model_returned LIKE ?", like, like)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("request_id LIKE ? OR input_excerpt LIKE ? OR output_excerpt LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []AIRun
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		if len(list[i].Candidates) == 0 || string(list[i].Candidates) == "null" {
			list[i].Candidates = rawJSON([]any{})
		}
		if len(list[i].Boundary) == 0 || string(list[i].Boundary) == "null" {
			list[i].Boundary = rawJSON(s.boundary())
		}
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleGetAIRun(c *gin.Context) {
	var run AIRun
	if err := s.db.Where("id = ?", c.Param("id")).First(&run).Error; err != nil {
		s.notFound(c, "AI 运行记录不存在")
		return
	}
	if len(run.Candidates) == 0 || string(run.Candidates) == "null" {
		run.Candidates = rawJSON([]any{})
	}
	if len(run.Boundary) == 0 || string(run.Boundary) == "null" {
		run.Boundary = rawJSON(s.boundary())
	}
	s.ok(c, run)
}

var _ = http.StatusOK
var _ = gorm.ErrRecordNotFound
