package app

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func validMCPURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	if strings.HasPrefix(lower, "mcp://") {
		return len(raw) > len("mcp://")+1
	}
	return validURL(raw) && strings.Contains(strings.TrimPrefix(strings.TrimPrefix(lower, "https://"), "http://"), ".")
}

func defaultToolSkills() []string {
	return []string{"list_resources", "call_tool"}
}

func (s *Server) canManageTool(c *gin.Context, t McpTool) bool {
	role := c.GetString("role")
	if role == "platform_admin" || role == "ops" {
		return true
	}
	return t.OwnerUser != "" && t.OwnerUser == actorKey(role)
}

func (s *Server) denyToolOwnership(c *gin.Context, action string) {
	s.audit(c, "MCP 工具", action, "非创建者访问或操作 MCP 工具被拒绝", "拒绝", true)
	s.fail(c, http.StatusForbidden, "FORBIDDEN", "仅工具创建者可见与操作", "已记录安全审计")
}

func (s *Server) handleListMcpTools(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpTool{})
	role := c.GetString("role")
	if role != "platform_admin" && role != "ops" {
		q = q.Where("owner_user = ?", actorKey(role))
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR url LIKE ? OR owner_user LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpTool
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].Skills = ensureArrayJSON(list[i].Skills)
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type mcpToolCreateReq struct {
	Name     string `json:"name"`
	URL      string `json:"url"`
	AuthType string `json:"authType"`
	Token    string `json:"token"`
	Owner    string `json:"owner"`
}

func (s *Server) handleCreateMcpTool(c *gin.Context) {
	var req mcpToolCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	add := func(f, m string) { errs = append(errs, FieldError{Field: f, Message: m}) }
	if strings.TrimSpace(req.Name) == "" {
		add("name", "工具名称不能为空")
	}
	if strings.TrimSpace(req.URL) == "" {
		add("url", "MCP 端点地址不能为空")
	} else if !validMCPURL(req.URL) {
		add("url", "MCP 端点地址格式错误，应形如 mcp://host/path")
	}
	if req.AuthType != "请求头 Token" && req.AuthType != "无认证" {
		add("authType", "认证方式须为 请求头 Token 或 无认证")
	}
	if len(errs) > 0 {
		s.bad(c, "MCP 工具参数校验失败", errs...)
		return
	}
	var dup int64
	_ = s.db.Model(&McpTool{}).Where("url = ?", strings.TrimSpace(req.URL)).Count(&dup).Error
	if dup > 0 {
		s.conflict(c, "该 MCP 端点地址已登记")
		return
	}
	role := c.GetString("role")
	owner := actorKey(role)
	if role == "platform_admin" || role == "ops" {
		if requested := strings.TrimSpace(req.Owner); requested != "" {
			owner = requested
		}
	} else if requested := strings.TrimSpace(req.Owner); requested != "" && requested != owner {
		s.audit(c, "MCP 工具", "添加 MCP 工具", "非管理角色尝试指定工具归属为 "+requested+"，已强制收归创建者", "拒绝归属伪造", true)
	}
	now := time.Now().UTC()
	status := "可用"
	lastErr := ""
	if req.AuthType == "请求头 Token" && strings.TrimSpace(req.Token) == "" {
		status = "不可用"
		lastErr = "缺少认证令牌，握手未完成（演示登记端点，未发起外部网络调用）"
	}
	tool := McpTool{
		ID:              newID("tool"),
		Name:            strings.TrimSpace(req.Name),
		URL:             strings.TrimSpace(req.URL),
		AuthType:        req.AuthType,
		AuthSecretEnc:   encryptSecret(req.Token),
		OwnerUser:       owner,
		Skills:          rawJSON(defaultToolSkills()),
		Status:          status,
		Calls:           0,
		LastError:       lastErr,
		LastHandshakeAt: &now,
		HandshakeNote:   "演示登记端点，未发起外部网络调用",
		DemoData:        false,
		CreatedAt:       now,
	}
	if err := s.db.Create(&tool).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 工具", "添加 MCP 工具", fmt.Sprintf("添加 MCP 工具 %s（%s），状态 %s", tool.ID, tool.Name, tool.Status), "通过", false)
	s.created(c, tool)
}

func (s *Server) handleGetMcpTool(c *gin.Context) {
	var tool McpTool
	if err := s.db.Where("id = ?", c.Param("id")).First(&tool).Error; err != nil {
		s.notFound(c, "MCP 工具不存在")
		return
	}
	if !s.canManageTool(c, tool) {
		s.denyToolOwnership(c, "查看工具详情")
		return
	}
	tool.Skills = ensureArrayJSON(tool.Skills)
	s.ok(c, tool)
}

type mcpToolPatchReq struct {
	Name     *string `json:"name"`
	URL      *string `json:"url"`
	AuthType *string `json:"authType"`
	Token    *string `json:"token"`
}

func (s *Server) handlePatchMcpTool(c *gin.Context) {
	var tool McpTool
	if err := s.db.Where("id = ?", c.Param("id")).First(&tool).Error; err != nil {
		s.notFound(c, "MCP 工具不存在")
		return
	}
	if !s.canManageTool(c, tool) {
		s.denyToolOwnership(c, "更新工具配置")
		return
	}
	var req mcpToolPatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "工具名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.URL != nil {
		if !validMCPURL(*req.URL) {
			s.bad(c, "MCP 端点地址格式错误", FieldError{Field: "url", Message: "地址格式错误"})
			return
		}
		updates["url"] = strings.TrimSpace(*req.URL)
	}
	if req.AuthType != nil {
		if *req.AuthType != "请求头 Token" && *req.AuthType != "无认证" {
			s.bad(c, "认证方式不合法", FieldError{Field: "authType", Message: "取值不合法"})
			return
		}
		updates["auth_type"] = *req.AuthType
	}
	if req.Token != nil {
		updates["auth_secret_enc"] = encryptSecret(*req.Token)
	}
	if len(updates) > 0 {
		if err := s.db.Model(&McpTool{}).Where("id = ?", tool.ID).Updates(updates).Error; err != nil {
			apiErr(c, err)
			return
		}
	}
	_ = s.db.Where("id = ?", tool.ID).First(&tool).Error
	tool.Skills = ensureArrayJSON(tool.Skills)
	s.audit(c, "MCP 工具", "更新工具配置", fmt.Sprintf("更新 MCP 工具 %s 配置", tool.ID), "通过", false)
	s.ok(c, tool)
}

func (s *Server) handleRefreshMcpTool(c *gin.Context) {
	var tool McpTool
	if err := s.db.Where("id = ?", c.Param("id")).First(&tool).Error; err != nil {
		s.notFound(c, "MCP 工具不存在")
		return
	}
	if !s.canManageTool(c, tool) {
		s.denyToolOwnership(c, "刷新工具握手")
		return
	}
	now := time.Now().UTC()
	status := "可用"
	lastErr := ""
	if !validMCPURL(tool.URL) {
		status = "不可用"
		lastErr = "端点地址无效，握手失败"
	} else if tool.AuthType == "请求头 Token" && tool.AuthSecretEnc == "" {
		status = "不可用"
		lastErr = "缺少认证令牌，握手失败（演示登记端点，未发起外部网络调用）"
	}
	updates := map[string]any{
		"status":            status,
		"last_error":        lastErr,
		"last_handshake_at": now,
		"handshake_note":    "演示登记端点，未发起外部网络调用",
	}
	if len(jsonStrings(tool.Skills)) == 0 {
		updates["skills"] = rawJSON(defaultToolSkills())
	}
	if err := s.db.Model(&McpTool{}).Where("id = ?", tool.ID).Updates(updates).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", tool.ID).First(&tool).Error
	tool.Skills = ensureArrayJSON(tool.Skills)
	s.audit(c, "MCP 工具", "刷新工具握手", fmt.Sprintf("刷新 MCP 工具 %s，状态 %s", tool.ID, tool.Status), "通过", false)
	s.ok(c, tool)
}

func (s *Server) handleToggleMcpTool(c *gin.Context) {
	var tool McpTool
	if err := s.db.Where("id = ?", c.Param("id")).First(&tool).Error; err != nil {
		s.notFound(c, "MCP 工具不存在")
		return
	}
	if !s.canManageTool(c, tool) {
		s.denyToolOwnership(c, "上下线工具")
		return
	}
	now := time.Now().UTC()
	updates := map[string]any{}
	if tool.Status == "可用" {
		updates["status"] = "不可用"
		updates["last_error"] = "已手动下线，工具不可调用"
	} else {
		if tool.AuthType == "请求头 Token" && tool.AuthSecretEnc == "" {
			updates["status"] = "不可用"
			updates["last_error"] = "缺少认证令牌，无法上线"
		} else {
			updates["status"] = "可用"
			updates["last_error"] = ""
			updates["last_handshake_at"] = now
		}
	}
	if err := s.db.Model(&McpTool{}).Where("id = ?", tool.ID).Updates(updates).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", tool.ID).First(&tool).Error
	tool.Skills = ensureArrayJSON(tool.Skills)
	s.audit(c, "MCP 工具", "上下线工具", fmt.Sprintf("切换 MCP 工具 %s 状态为 %s", tool.ID, tool.Status), "通过", false)
	s.ok(c, tool)
}

// ---------- Resources ----------

type mcpResourceCreateReq struct {
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Address    string         `json:"address"`
	Protocol   string         `json:"protocol"`
	Version    string         `json:"version"`
	Capability map[string]any `json:"capability"`
}

func (s *Server) mcpOwnerGuard(c *gin.Context, owner, action string) bool {
	role := c.GetString("role")
	if role == "platform_admin" || role == "ops" {
		return true
	}
	if role == "developer" && owner != "" && owner == actorDisplay("developer") {
		return true
	}
	s.audit(c, "MCP 权限", action, "应用开发者越权操作非本人创建的 MCP 资源被拒绝", "拒绝", true)
	s.fail(c, 403, "FORBIDDEN", "应用开发者仅可操作本人创建的 MCP 资源/部署/凭据", "已记录安全审计")
	return false
}

func (s *Server) handleListMcpResources(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpResource{})
	if c.GetString("role") == "developer" {
		q = q.Where("owner_user = ?", actorDisplay("developer"))
	}
	if kind := strings.TrimSpace(c.Query("kind")); kind != "" {
		q = q.Where("kind = ?", kind)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR address LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpResource
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleCreateMcpResource(c *gin.Context) {
	var req mcpResourceCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "资源名称不能为空"})
	}
	if req.Kind != "model" && req.Kind != "agent" && req.Kind != "tool" {
		errs = append(errs, FieldError{Field: "kind", Message: "资源类型须为 model/agent/tool"})
	}
	if strings.TrimSpace(req.Address) == "" {
		errs = append(errs, FieldError{Field: "address", Message: "资源地址不能为空"})
	} else if !validURL(req.Address) {
		errs = append(errs, FieldError{Field: "address", Message: "资源地址格式错误"})
	}
	if len(errs) > 0 {
		s.bad(c, "资源接入参数校验失败", errs...)
		return
	}
	protocol := strings.TrimSpace(req.Protocol)
	if protocol == "" {
		if req.Kind == "agent" {
			protocol = "A2A"
		} else if req.Kind == "tool" {
			protocol = "MCP"
		} else {
			protocol = "开放接口协议（OpenAI 兼容）"
		}
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		version = "2025-03-26"
	}
	capRaw := rawJSON(req.Capability)
	if req.Capability == nil {
		capRaw = rawJSON(map[string]any{})
	}
	res := McpResource{
		ID: newID("res"), Name: strings.TrimSpace(req.Name), Kind: req.Kind, Protocol: protocol,
		Address: strings.TrimSpace(req.Address), Version: version, Capability: capRaw,
		Status: "可用", OwnerUser: actorDisplay(c.GetString("role")), CreatedAt: time.Now().UTC(),
	}
	if err := s.db.Create(&res).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "协议化资源", "添加协议化资源", fmt.Sprintf("添加资源 %s（%s，%s）", res.ID, res.Name, res.Kind), "通过", false)
	s.created(c, res)
}

// ---------- Templates ----------

type mcpTemplateCreateReq struct {
	Name            string         `json:"name"`
	Scenario        string         `json:"scenario"`
	Kind            string         `json:"kind"`
	Description     string         `json:"description"`
	Version         string         `json:"version"`
	SensorEndpoints []string       `json:"sensorEndpoints"`
	Thresholds      map[string]any `json:"thresholds"`
	CollectInterval string         `json:"collectInterval"`
	AlertRule       string         `json:"alertRule"`
	Config          map[string]any `json:"config"`
}

var templateScenarios = map[string]bool{"种植监测": true, "水肥管理": true, "病虫害防治": true, "气象预警": true}

func (s *Server) handleListMcpTemplates(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpTemplate{})
	role := c.GetString("role")
	if role != "platform_admin" && role != "ops" {
		q = q.Where("kind = ? OR owner_user = ?", "preset", actorKey(role))
	}
	if scenario := strings.TrimSpace(c.Query("scenario")); scenario != "" {
		q = q.Where("scenario = ?", scenario)
	}
	if kind := strings.TrimSpace(c.Query("kind")); kind != "" {
		q = q.Where("kind = ?", kind)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR description LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpTemplate
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		if len(list[i].Config) == 0 {
			list[i].Config = rawJSON(map[string]any{})
		}
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleCreateMcpTemplate(c *gin.Context) {
	var req mcpTemplateCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "模板名称不能为空"})
	}
	if strings.TrimSpace(req.Scenario) == "" {
		errs = append(errs, FieldError{Field: "scenario", Message: "场景不能为空"})
	} else if !templateScenarios[req.Scenario] {
		errs = append(errs, FieldError{Field: "scenario", Message: "场景须为 种植监测/水肥管理/病虫害防治/气象预警"})
	}
	if req.Kind != "preset" && req.Kind != "custom" {
		errs = append(errs, FieldError{Field: "kind", Message: "模板类型须为 preset/custom"})
	}
	if c.GetString("role") == "developer" && req.Kind == "preset" {
		s.audit(c, "MCP 模板", "新增服务模板", "应用开发者尝试创建 preset 模板被拒绝", "拒绝", true)
		s.fail(c, 403, "FORBIDDEN", "应用开发者仅可创建私有自定义模板，preset 模板由平台/运营发布", "已记录安全审计")
		return
	}
	if len(errs) > 0 {
		s.bad(c, "模板参数校验失败", errs...)
		return
	}
	cfg := map[string]any{}
	for k, v := range req.Config {
		cfg[k] = v
	}
	if len(req.SensorEndpoints) > 0 {
		cfg["sensorEndpoints"] = req.SensorEndpoints
	}
	if len(req.Thresholds) > 0 {
		cfg["thresholds"] = req.Thresholds
	}
	if req.CollectInterval != "" {
		cfg["collectInterval"] = req.CollectInterval
	}
	if req.AlertRule != "" {
		cfg["alertRule"] = req.AlertRule
	}
	version := strings.TrimSpace(req.Version)
	if version == "" {
		version = "v1.0"
	}
	status := "已发布"
	if req.Kind == "custom" {
		status = "草稿"
	}
	visible := ""
	if req.Kind == "custom" {
		visible = "owner"
	}
	tpl := McpTemplate{
		ID: newID("tpl"), Name: strings.TrimSpace(req.Name), Scenario: req.Scenario, Kind: req.Kind,
		Version: version, Description: req.Description, Config: rawJSON(cfg), Status: status,
		VisibleScope: visible, OwnerUser: actorKey(c.GetString("role")), CreatedAt: time.Now().UTC(),
	}
	if err := s.db.Create(&tpl).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 模板", "新增服务模板", fmt.Sprintf("新增模板 %s（%s，%s）", tpl.ID, tpl.Name, tpl.Kind), "通过", false)
	s.created(c, tpl)
}

type mcpTemplatePatchReq struct {
	Name            *string        `json:"name"`
	Scenario        *string        `json:"scenario"`
	Kind            *string        `json:"kind"`
	Description     *string        `json:"description"`
	Version         *string        `json:"version"`
	SensorEndpoints []string       `json:"sensorEndpoints"`
	Thresholds      map[string]any `json:"thresholds"`
	CollectInterval *string        `json:"collectInterval"`
	AlertRule       *string        `json:"alertRule"`
	Config          map[string]any `json:"config"`
}

func bumpMinorVersion(v string) string {
	trimmed := strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(trimmed, ".")
	if len(parts) == 2 {
		var major, minor int
		if _, err := fmt.Sscanf(parts[0], "%d", &major); err == nil {
			if _, err := fmt.Sscanf(parts[1], "%d", &minor); err == nil {
				return fmt.Sprintf("v%d.%d", major, minor+1)
			}
		}
	}
	if trimmed == "" {
		return "v1.1"
	}
	return "v" + trimmed + ".1"
}

func (s *Server) handlePatchMcpTemplate(c *gin.Context) {
	var tpl McpTemplate
	if err := s.db.Where("id = ?", c.Param("id")).First(&tpl).Error; err != nil {
		s.notFound(c, "服务模板不存在")
		return
	}
	role := c.GetString("role")
	if role != "platform_admin" && role != "ops" && tpl.OwnerUser != actorKey(role) {
		s.audit(c, "MCP 模板", "更新服务模板", "非创建者操作模板被拒绝", "拒绝", true)
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "仅模板创建者可修改模板", "")
		return
	}
	var req mcpTemplatePatchReq
	if err := decodeBody(c, &req); err != nil {
		bindFail(c)
		return
	}
	updates := map[string]any{}
	if req.Name != nil {
		if strings.TrimSpace(*req.Name) == "" {
			s.bad(c, "模板名称不能为空", FieldError{Field: "name", Message: "不能为空"})
			return
		}
		updates["name"] = strings.TrimSpace(*req.Name)
	}
	if req.Scenario != nil {
		if !templateScenarios[*req.Scenario] {
			s.bad(c, "场景取值不合法", FieldError{Field: "scenario", Message: "场景不合法"})
			return
		}
		updates["scenario"] = *req.Scenario
	}
	if req.Kind != nil {
		if *req.Kind != "preset" && *req.Kind != "custom" {
			s.bad(c, "模板类型不合法", FieldError{Field: "kind", Message: "类型不合法"})
			return
		}
		if *req.Kind == "preset" && role != "platform_admin" && role != "ops" {
			s.audit(c, "MCP 模板", "更新服务模板", "非平台/运营角色尝试将模板改为 preset 被拒绝", "拒绝", true)
			s.fail(c, http.StatusForbidden, "FORBIDDEN", "仅平台管理员/运营人员可发布 preset 模板", "已记录安全审计")
			return
		}
		updates["kind"] = *req.Kind
	}
	if req.Description != nil {
		updates["description"] = *req.Description
	}
	newVersion := bumpMinorVersion(tpl.Version)
	if req.Version != nil && strings.TrimSpace(*req.Version) != "" {
		newVersion = strings.TrimSpace(*req.Version)
	}
	updates["version"] = newVersion
	cfg := mustJSONMap(tpl.Config)
	if req.Config != nil {
		cfg = map[string]any{}
		for k, v := range req.Config {
			cfg[k] = v
		}
	}
	if len(req.SensorEndpoints) > 0 {
		cfg["sensorEndpoints"] = req.SensorEndpoints
	}
	if len(req.Thresholds) > 0 {
		cfg["thresholds"] = req.Thresholds
	}
	if req.CollectInterval != nil {
		cfg["collectInterval"] = *req.CollectInterval
	}
	if req.AlertRule != nil {
		cfg["alertRule"] = *req.AlertRule
	}
	updates["config"] = rawJSON(cfg)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		hist := McpTemplateVersion{
			ID: newID("tplver"), TemplateID: tpl.ID, Version: tpl.Version, Description: tpl.Description,
			Config: tpl.Config, Status: tpl.Status, CreatedAt: time.Now().UTC(),
		}
		if err := tx.Create(&hist).Error; err != nil {
			return err
		}
		return tx.Model(&McpTemplate{}).Where("id = ?", tpl.ID).Updates(updates).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", tpl.ID).First(&tpl).Error
	s.audit(c, "MCP 模板", "更新服务模板", fmt.Sprintf("更新模板 %s，版本 %s", tpl.ID, tpl.Version), "通过", false)
	s.ok(c, tpl)
}

func (s *Server) handleRollbackMcpTemplate(c *gin.Context) {
	var tpl McpTemplate
	if err := s.db.Where("id = ?", c.Param("id")).First(&tpl).Error; err != nil {
		s.notFound(c, "服务模板不存在")
		return
	}
	role := c.GetString("role")
	if role != "platform_admin" && role != "ops" && tpl.OwnerUser != actorKey(role) {
		s.audit(c, "MCP 模板", "回滚服务模板", "非创建者回滚模板被拒绝", "拒绝", true)
		s.fail(c, http.StatusForbidden, "FORBIDDEN", "仅模板创建者可回滚模板", "已记录安全审计")
		return
	}
	var hist McpTemplateVersion
	if err := s.db.Where("template_id = ?", tpl.ID).Order("created_at desc").First(&hist).Error; err != nil {
		s.conflict(c, "无历史版本可回退")
		return
	}
	err := s.db.Transaction(func(tx *gorm.DB) error {
		current := McpTemplateVersion{
			ID: newID("tplver"), TemplateID: tpl.ID, Version: tpl.Version, Description: tpl.Description,
			Config: tpl.Config, Status: tpl.Status, CreatedAt: time.Now().UTC(),
		}
		if err := tx.Create(&current).Error; err != nil {
			return err
		}
		if err := tx.Where("id = ?", hist.ID).Delete(&McpTemplateVersion{}).Error; err != nil {
			return err
		}
		return tx.Model(&McpTemplate{}).Where("id = ?", tpl.ID).Updates(map[string]any{
			"version": hist.Version, "description": hist.Description, "config": hist.Config, "status": "已回退",
		}).Error
	})
	if err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", tpl.ID).First(&tpl).Error
	s.audit(c, "MCP 模板", "回退模板版本", fmt.Sprintf("模板 %s 回退至 %s", tpl.ID, tpl.Version), "通过", false)
	s.ok(c, tpl)
}

// ---------- Services / Deployments ----------

func (s *Server) handleListMcpServices(c *gin.Context) {
	var list []McpServer
	_ = s.db.Order("created_at asc").Find(&list).Error
	out := make([]gin.H, 0, len(list))
	for _, sv := range list {
		out = append(out, gin.H{
			"id": sv.ID, "templateId": sv.TemplateID, "name": sv.Name, "version": sv.Version,
			"prevVersion": sv.PrevVersion, "instances": sv.Instances, "spec": sv.Spec,
			"status": sv.Status, "owner": sv.OwnerUser, "createdAt": sv.CreatedAt, "updatedAt": sv.UpdatedAt,
		})
	}
	s.ok(c, out)
}

type mcpScaleReq struct {
	Type      string `json:"type"`
	Instances *int   `json:"instances"`
	CPUCores  *int   `json:"cpuCores"`
	AutoScale *bool  `json:"autoScale"`
}

func (s *Server) handleScaleMcpService(c *gin.Context) {
	var sv McpServer
	if err := s.db.Where("id = ?", c.Param("id")).First(&sv).Error; err != nil {
		s.notFound(c, "MCP 服务不存在")
		return
	}
	if !s.mcpOwnerGuard(c, sv.OwnerUser, "扩展服务") {
		return
	}
	var req mcpScaleReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if req.Type != "horizontal" && req.Type != "vertical" {
		errs = append(errs, FieldError{Field: "type", Message: "扩展类型须为 horizontal/vertical"})
	}
	if req.Instances != nil && *req.Instances < 0 {
		errs = append(errs, FieldError{Field: "instances", Message: "实例数不能为负数"})
	}
	if req.CPUCores != nil && *req.CPUCores < 0 {
		errs = append(errs, FieldError{Field: "cpuCores", Message: "CPU 核数不能为负数"})
	}
	if len(errs) > 0 {
		s.bad(c, "扩展参数校验失败", errs...)
		return
	}
	instances := sv.Instances
	if req.Instances != nil {
		instances = *req.Instances
	}
	if instances <= 0 {
		instances = 1
	}
	spec := mustJSONMap(sv.Spec)
	if req.CPUCores != nil {
		spec["cpu"] = *req.CPUCores
	}
	if req.AutoScale != nil {
		spec["autoScale"] = *req.AutoScale
	}
	now := time.Now().UTC()
	if err := s.db.Model(&McpServer{}).Where("id = ?", sv.ID).Updates(map[string]any{
		"instances": instances, "spec": rawJSON(spec), "status": "运行中",
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	dep := McpDeployment{
		ID: newID("dep"), ServiceID: sv.ID, Name: "扩展 · " + sv.Name, Mode: "one", Order: "sequential",
		Init: "资源校验", InitConfig: rawJSON(map[string]any{}), Status: "部署成功", Progress: 100,
		Report:    rawJSON(map[string]any{"action": "scale", "type": req.Type, "instances": instances}),
		CreatedAt: now, FinishedAt: &now,
	}
	if err := s.db.Create(&dep).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 服务", "扩展服务", fmt.Sprintf("服务 %s 扩展类型 %s，实例数 %d", sv.ID, req.Type, instances), "通过", false)
	s.ok(c, dep)
}

type mcpUpgradeReq struct {
	Version   string  `json:"version"`
	Strategy  string  `json:"strategy"`
	GrayRatio float64 `json:"grayRatio"`
}

func (s *Server) handleUpgradeMcpService(c *gin.Context) {
	var sv McpServer
	if err := s.db.Where("id = ?", c.Param("id")).First(&sv).Error; err != nil {
		s.notFound(c, "MCP 服务不存在")
		return
	}
	if !s.mcpOwnerGuard(c, sv.OwnerUser, "升级服务") {
		return
	}
	var req mcpUpgradeReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Version) == "" {
		errs = append(errs, FieldError{Field: "version", Message: "目标版本不能为空"})
	}
	if req.Strategy != "灰度试点" && req.Strategy != "放量" && req.Strategy != "全量" {
		errs = append(errs, FieldError{Field: "strategy", Message: "升级策略须为 灰度试点/放量/全量"})
	}
	if req.GrayRatio < 0 || req.GrayRatio > 1 {
		errs = append(errs, FieldError{Field: "grayRatio", Message: "灰度比例须在 0-1 之间"})
	}
	if len(errs) > 0 {
		s.bad(c, "升级参数校验失败", errs...)
		return
	}
	oldVersion := sv.Version
	now := time.Now().UTC()
	if err := s.db.Model(&McpServer{}).Where("id = ?", sv.ID).Updates(map[string]any{
		"version": req.Version, "prev_version": oldVersion, "status": "运行中",
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	dep := McpDeployment{
		ID: newID("dep"), ServiceID: sv.ID, Name: "升级 · " + sv.Name + " → " + req.Version, Mode: "one", Order: "sequential",
		Init: "版本校验", InitConfig: rawJSON(map[string]any{}), Status: "部署成功", Progress: 100,
		Report:    rawJSON(map[string]any{"action": "upgrade", "from": oldVersion, "to": req.Version, "strategy": req.Strategy, "grayRatio": req.GrayRatio}),
		CreatedAt: now, FinishedAt: &now,
	}
	if err := s.db.Create(&dep).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 服务", "升级服务", fmt.Sprintf("服务 %s 版本 %s → %s，策略 %s", sv.ID, oldVersion, req.Version, req.Strategy), "通过", false)
	s.ok(c, dep)
}

type mcpRollbackReq struct {
	Version string `json:"version"`
}

func (s *Server) handleRollbackMcpService(c *gin.Context) {
	var sv McpServer
	if err := s.db.Where("id = ?", c.Param("id")).First(&sv).Error; err != nil {
		s.notFound(c, "MCP 服务不存在")
		return
	}
	if !s.mcpOwnerGuard(c, sv.OwnerUser, "回滚服务") {
		return
	}
	var req mcpRollbackReq
	_ = decodeBody(c, &req)
	target := strings.TrimSpace(req.Version)
	if target == "" {
		target = strings.TrimSpace(sv.PrevVersion)
	}
	now := time.Now().UTC()
	if target == "" {
		alert := McpAlert{
			ID: newID("alert"), Level: "二级", Type: "性能", Target: sv.Name,
			Threshold: "回滚目标版本可用", Actual: "无可用历史版本", Status: "待处理",
			NotifyChannels: rawJSON([]string{"站内消息", "运维群"}), Handler: "",
			Resolution: "", CreatedAt: now,
		}
		_ = s.db.Create(&alert).Error
		s.audit(c, "MCP 服务", "回滚服务", fmt.Sprintf("服务 %s 回滚失败：无可用历史版本，已转人工并生成告警 %s", sv.ID, alert.ID), "失败", false)
		s.fail(c, http.StatusConflict, "CONFLICT", "回滚失败：无可用历史版本，已转人工处理并生成告警", alert.ID)
		return
	}
	old := sv.Version
	if err := s.db.Model(&McpServer{}).Where("id = ?", sv.ID).Updates(map[string]any{
		"version": target, "prev_version": old, "status": "运行中",
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	dep := McpDeployment{
		ID: newID("dep"), ServiceID: sv.ID, Name: "回滚 · " + sv.Name + " → " + target, Mode: "one", Order: "sequential",
		Init: "版本校验", InitConfig: rawJSON(map[string]any{}), Status: "部署成功", Progress: 100,
		Report:    rawJSON(map[string]any{"action": "rollback", "from": old, "to": target}),
		CreatedAt: now, FinishedAt: &now,
	}
	if err := s.db.Create(&dep).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 服务", "回滚服务", fmt.Sprintf("服务 %s 版本 %s 回滚至 %s", sv.ID, old, target), "通过", false)
	s.ok(c, dep)
}

type mcpDeploymentCreateReq struct {
	ServiceIDs []string       `json:"serviceIds"`
	TemplateID string         `json:"templateId"`
	Name       string         `json:"name"`
	Mode       string         `json:"mode"`
	Order      string         `json:"order"`
	InitConfig map[string]any `json:"initConfig"`
}

func (s *Server) handleListMcpDeployments(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpDeployment{})
	if c.GetString("role") == "developer" {
		q = q.Where("owner_user = ?", actorDisplay("developer"))
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if mode := strings.TrimSpace(c.Query("mode")); mode != "" {
		q = q.Where("mode = ?", mode)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR id LIKE ? OR service_id LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpDeployment
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		if len(list[i].Report) == 0 {
			list[i].Report = rawJSON(map[string]any{})
		}
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

func (s *Server) handleCreateMcpDeployment(c *gin.Context) {
	var req mcpDeploymentCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "部署任务名称不能为空"})
	}
	if req.Mode != "one" && req.Mode != "batch" {
		errs = append(errs, FieldError{Field: "mode", Message: "部署模式须为 one/batch"})
	}
	if req.Order != "sequential" && req.Order != "concurrent" {
		errs = append(errs, FieldError{Field: "order", Message: "执行顺序须为 sequential/concurrent"})
	}
	templateID := strings.TrimSpace(req.TemplateID)
	if templateID != "" {
		var cnt int64
		_ = s.db.Model(&McpTemplate{}).Where("id = ?", templateID).Count(&cnt).Error
		if cnt == 0 {
			errs = append(errs, FieldError{Field: "templateId", Message: "模板不存在"})
		}
	}
	validServiceIDs := make([]string, 0, len(req.ServiceIDs))
	for _, sid := range req.ServiceIDs {
		sid = strings.TrimSpace(sid)
		if sid == "" {
			continue
		}
		var cnt int64
		_ = s.db.Model(&McpServer{}).Where("id = ?", sid).Count(&cnt).Error
		if cnt == 0 {
			errs = append(errs, FieldError{Field: "serviceIds", Message: "服务不存在：" + sid})
		} else {
			validServiceIDs = append(validServiceIDs, sid)
		}
	}
	if req.Mode == "one" && len(validServiceIDs) == 0 {
		errs = append(errs, FieldError{Field: "serviceIds", Message: "单服务部署必须指定 serviceIds"})
	}
	if req.Mode == "batch" && templateID == "" && len(validServiceIDs) == 0 {
		errs = append(errs, FieldError{Field: "serviceIds", Message: "批量部署需指定模板或服务列表"})
	}
	if len(errs) > 0 {
		s.bad(c, "部署资源校验失败，禁止启动部署", errs...)
		return
	}
	if c.GetString("role") == "developer" {
		for _, sid := range validServiceIDs {
			var sv McpServer
			if err := s.db.Where("id = ?", sid).First(&sv).Error; err != nil || sv.OwnerUser != actorDisplay("developer") {
				s.audit(c, "MCP 服务部署", "创建部署任务", "应用开发者尝试部署非本人创建的 MCP 服务被拒绝", "拒绝", true)
				s.fail(c, 403, "FORBIDDEN", "应用开发者仅可部署本人创建的 MCP 服务", "已记录安全审计")
				return
			}
		}
		if templateID != "" {
			var tpl McpTemplate
			if err := s.db.Where("id = ?", templateID).First(&tpl).Error; err == nil {
				allowed := tpl.Kind == "preset" && tpl.Status == "已发布"
				if tpl.Kind != "preset" && tpl.OwnerUser == actorKey("developer") && tpl.Status == "草稿" {
					allowed = true
				}
				if !allowed {
					s.audit(c, "MCP 服务部署", "创建部署任务", "应用开发者尝试使用未授权/未发布模板部署被拒绝", "拒绝", true)
					s.fail(c, 403, "FORBIDDEN", "应用开发者仅可使用已发布 preset 模板或本人草稿模板", "已记录安全审计")
					return
				}
			}
		}
	}
	now := time.Now().UTC()
	serviceID := ""
	if len(validServiceIDs) > 0 {
		serviceID = validServiceIDs[0]
	}
	initConfig := req.InitConfig
	if initConfig == nil {
		initConfig = map[string]any{}
	}
	dep := McpDeployment{
		ID: newID("dep"), ServiceID: serviceID, Name: strings.TrimSpace(req.Name), Mode: req.Mode, Order: req.Order,
		OwnerUser: actorDisplay(c.GetString("role")),
		Init:      "环境/依赖/参数/健康检查", InitConfig: rawJSON(initConfig), TemplateID: templateID,
		ServiceIDs: rawJSON(validServiceIDs), Status: "待部署", Progress: 0,
		Report:    rawJSON(map[string]any{"checks": []string{"资源与依赖校验通过", "模板与初始化参数校验通过"}, "templateId": templateID, "serviceIds": validServiceIDs}),
		CreatedAt: now,
	}
	if err := s.db.Create(&dep).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 服务部署", "创建部署任务", fmt.Sprintf("创建部署任务 %s（%s，%s）", dep.ID, dep.Name, dep.Mode), "通过", false)
	s.created(c, dep)
}

func (s *Server) handleGetMcpDeployment(c *gin.Context) {
	var dep McpDeployment
	if err := s.db.Where("id = ?", c.Param("id")).First(&dep).Error; err != nil {
		s.notFound(c, "部署任务不存在")
		return
	}
	if !s.mcpOwnerGuard(c, dep.OwnerUser, "查看部署任务") {
		return
	}
	if len(dep.Report) == 0 {
		dep.Report = rawJSON(map[string]any{})
	}
	s.ok(c, dep)
}

func (s *Server) handleCancelMcpDeployment(c *gin.Context) {
	var dep McpDeployment
	if err := s.db.Where("id = ?", c.Param("id")).First(&dep).Error; err != nil {
		s.notFound(c, "部署任务不存在")
		return
	}
	if !s.mcpOwnerGuard(c, dep.OwnerUser, "取消部署任务") {
		return
	}
	if dep.Status != "待部署" && dep.Status != "部署中" {
		s.audit(c, "MCP 服务部署", "取消部署任务", fmt.Sprintf("部署任务 %s 状态 %s 不可取消", dep.ID, dep.Status), "拒绝", false)
		s.conflict(c, "仅待部署或部署中的任务可取消")
		return
	}
	now := time.Now().UTC()
	if err := s.db.Model(&McpDeployment{}).Where("id = ?", dep.ID).Updates(map[string]any{"status": "已取消", "finished_at": now}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", dep.ID).First(&dep).Error
	s.audit(c, "MCP 服务部署", "取消部署任务", fmt.Sprintf("取消部署任务 %s", dep.ID), "通过", false)
	s.ok(c, dep)
}

// ---------- Alerts ----------

func (s *Server) handleListMcpAlerts(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpAlert{})
	if c.GetString("role") == "developer" {
		q = q.Where("owner_user = ?", actorDisplay("developer"))
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if level := strings.TrimSpace(c.Query("level")); level != "" {
		q = q.Where("level = ?", level)
	}
	if typ := strings.TrimSpace(c.Query("type")); typ != "" {
		q = q.Where("type = ?", typ)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("target LIKE ? OR threshold LIKE ? OR actual LIKE ?", like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpAlert
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].NotifyChannels = ensureArrayJSON(list[i].NotifyChannels)
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type mcpAlertResolveReq struct {
	Resolution string `json:"resolution"`
	Handler    string `json:"handler"`
}

func (s *Server) handleResolveMcpAlert(c *gin.Context) {
	var alert McpAlert
	if err := s.db.Where("id = ?", c.Param("id")).First(&alert).Error; err != nil {
		s.notFound(c, "告警不存在")
		return
	}
	if !s.mcpOwnerGuard(c, alert.OwnerUser, "处置告警") {
		return
	}
	var req mcpAlertResolveReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if strings.TrimSpace(req.Resolution) == "" {
		s.bad(c, "处置说明不能为空", FieldError{Field: "resolution", Message: "处置说明必填"})
		return
	}
	now := time.Now().UTC()
	handler := strings.TrimSpace(req.Handler)
	if handler == "" {
		handler = actorDisplay(c.GetString("role"))
	}
	if err := s.db.Model(&McpAlert{}).Where("id = ?", alert.ID).Updates(map[string]any{
		"status": "已处置", "resolution": strings.TrimSpace(req.Resolution), "handler": handler, "handled_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", alert.ID).First(&alert).Error
	alert.NotifyChannels = ensureArrayJSON(alert.NotifyChannels)
	s.audit(c, "MCP 运行监控", "告警处置回写", fmt.Sprintf("处置告警 %s：%s", alert.ID, req.Resolution), "通过", false)
	s.ok(c, alert)
}

// ---------- Credentials ----------

func (s *Server) handleListMcpCredentials(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&McpCredential{})
	if c.GetString("role") == "developer" {
		q = q.Where("owner_user = ?", actorDisplay("developer"))
	}
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("agent_name LIKE ? OR cred_prefix LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []McpCredential
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].ReadScope = ensureArrayJSON(list[i].ReadScope)
		list[i].ExecuteScope = ensureArrayJSON(list[i].ExecuteScope)
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type mcpCredentialCreateReq struct {
	AgentName    string   `json:"agentName"`
	ReadScope    []string `json:"readScope"`
	ExecuteScope []string `json:"executeScope"`
}

func (s *Server) handleCreateMcpCredential(c *gin.Context) {
	var req mcpCredentialCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if strings.TrimSpace(req.AgentName) == "" {
		s.bad(c, "智能体名称不能为空", FieldError{Field: "agentName", Message: "智能体名称不能为空"})
		return
	}
	credential := "cred-" + randomHex(12)
	now := time.Now().UTC()
	row := McpCredential{
		ID: newID("cred"), AgentName: strings.TrimSpace(req.AgentName), OwnerUser: actorDisplay(c.GetString("role")), CredPrefix: maskCredPrefix(credential),
		CredHash: hashSecret("mcp-credential", credential), ReadScope: rawJSON(req.ReadScope),
		ExecuteScope: rawJSON(req.ExecuteScope), Status: "有效", RotatedAt: now.Format(time.RFC3339), CreatedAt: now,
	}
	if err := s.db.Create(&row).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 认证", "颁发智能体凭据", fmt.Sprintf("为 %s 颁发凭据 %s（仅展示一次）", row.AgentName, row.ID), "通过", false)
	s.created(c, gin.H{
		"id":         row.ID,
		"agentName":  row.AgentName,
		"credential": credential,
		"warning":    "凭据完整值仅展示一次，请立即保存；轮换后旧凭据立即失效",
	})
}

func (s *Server) handleRotateMcpCredential(c *gin.Context) {
	var row McpCredential
	if err := s.db.Where("id = ?", c.Param("id")).First(&row).Error; err != nil {
		s.notFound(c, "凭据不存在")
		return
	}
	if !s.mcpOwnerGuard(c, row.OwnerUser, "轮换凭据") {
		return
	}
	if row.Status == "已吊销" {
		s.conflict(c, "凭据已吊销，不可轮换")
		return
	}
	credential := "cred-" + randomHex(12)
	now := time.Now().UTC()
	if err := s.db.Model(&McpCredential{}).Where("id = ?", row.ID).Updates(map[string]any{
		"cred_prefix": maskCredPrefix(credential),
		"cred_hash":   hashSecret("mcp-credential", credential),
		"rotated_at":  now.Format(time.RFC3339),
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 认证", "轮换智能体凭据", fmt.Sprintf("轮换凭据 %s，旧凭据立即失效", row.ID), "通过", false)
	s.ok(c, gin.H{
		"id":         row.ID,
		"agentName":  row.AgentName,
		"credential": credential,
		"warning":    "新凭据仅展示一次，旧凭据立即失效",
	})
}

func (s *Server) handleRevokeMcpCredential(c *gin.Context) {
	var row McpCredential
	if err := s.db.Where("id = ?", c.Param("id")).First(&row).Error; err != nil {
		s.notFound(c, "凭据不存在")
		return
	}
	if !s.mcpOwnerGuard(c, row.OwnerUser, "吊销凭据") {
		return
	}
	if err := s.db.Model(&McpCredential{}).Where("id = ?", row.ID).Update("status", "已吊销").Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", row.ID).First(&row).Error
	row.ReadScope = ensureArrayJSON(row.ReadScope)
	row.ExecuteScope = ensureArrayJSON(row.ExecuteScope)
	s.audit(c, "MCP 认证", "吊销智能体凭据", fmt.Sprintf("吊销凭据 %s", row.ID), "通过", false)
	s.ok(c, row)
}

// ---------- Route policy ----------

func (s *Server) handleGetMcpRoutePolicy(c *gin.Context) {
	var p McpRoutePolicy
	if err := s.db.Where("id = ?", "default").First(&p).Error; err != nil {
		p = McpRoutePolicy{
			ID: "default", Strategy: "weighted", CacheEnabled: true, CacheTtlSec: 300,
			Nodes:     rawJSON([]map[string]any{{"id": "node-01", "load": 62, "weight": 0.3}, {"id": "node-02", "load": 58, "weight": 0.25}}),
			UpdatedAt: time.Now().UTC(),
		}
		if err2 := s.db.Create(&p).Error; err2 != nil {
			apiErr(c, err2)
			return
		}
	}
	p.Nodes = ensureArrayJSON(p.Nodes)
	s.ok(c, p)
}

type mcpRoutePolicyReq struct {
	Strategy     string           `json:"strategy"`
	CacheEnabled bool             `json:"cacheEnabled"`
	CacheTTLSec  int              `json:"cacheTtlSec"`
	Nodes        []map[string]any `json:"nodes"`
}

func (s *Server) handlePutMcpRoutePolicy(c *gin.Context) {
	if c.GetString("role") == "developer" {
		s.audit(c, "MCP 路由治理", "保存路由与缓存策略", "应用开发者尝试修改全局路由策略被拒绝", "拒绝", true)
		s.fail(c, 403, "FORBIDDEN", "应用开发者无权修改全局 MCP 路由与缓存策略", "已记录安全审计")
		return
	}
	var req mcpRoutePolicyReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if req.Strategy != "round_robin" && req.Strategy != "least_conn" && req.Strategy != "weighted" {
		errs = append(errs, FieldError{Field: "strategy", Message: "策略须为 round_robin/least_conn/weighted"})
	}
	if req.CacheEnabled && req.CacheTTLSec <= 0 {
		errs = append(errs, FieldError{Field: "cacheTtlSec", Message: "启用缓存须设置失效周期（秒）"})
	}
	if req.CacheTTLSec < 0 || req.CacheTTLSec > 86400 {
		errs = append(errs, FieldError{Field: "cacheTtlSec", Message: "缓存周期须在 0-86400 秒"})
	}
	for i, n := range req.Nodes {
		if id, _ := n["id"].(string); strings.TrimSpace(id) == "" {
			errs = append(errs, FieldError{Field: fmt.Sprintf("nodes[%d].id", i), Message: "节点 ID 不能为空"})
		}
	}
	if len(errs) > 0 {
		s.bad(c, "MCP 路由/缓存策略校验失败", errs...)
		return
	}
	var p McpRoutePolicy
	err := s.db.Where("id = ?", "default").First(&p).Error
	if err != nil {
		p = McpRoutePolicy{ID: "default"}
	}
	now := time.Now().UTC()
	p.Strategy = req.Strategy
	p.CacheEnabled = req.CacheEnabled
	p.CacheTtlSec = req.CacheTTLSec
	p.Nodes = rawJSON(req.Nodes)
	p.UpdatedAt = now
	if err := s.db.Save(&p).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 路由治理", "保存路由与缓存策略", fmt.Sprintf("保存策略 %s，缓存 %v/%ds", p.Strategy, p.CacheEnabled, p.CacheTtlSec), "通过", false)
	s.ok(c, p)
}

// ---------- Conversions ----------

func (s *Server) handleListConversions(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&ConversionRule{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR scenario LIKE ? OR source_format LIKE ? OR target_format LIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []ConversionRule
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type conversionCreateReq struct {
	Name         string         `json:"name"`
	SourceFormat string         `json:"sourceFormat"`
	TargetFormat string         `json:"targetFormat"`
	Scenario     string         `json:"scenario"`
	Mode         string         `json:"mode"`
	Config       map[string]any `json:"config"`
}

func (s *Server) handleCreateConversion(c *gin.Context) {
	var req conversionCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "规则名称不能为空"})
	}
	if strings.TrimSpace(req.SourceFormat) == "" {
		errs = append(errs, FieldError{Field: "sourceFormat", Message: "源格式不能为空"})
	}
	if strings.TrimSpace(req.TargetFormat) == "" {
		errs = append(errs, FieldError{Field: "targetFormat", Message: "目标格式不能为空"})
	}
	if strings.TrimSpace(req.Scenario) == "" {
		errs = append(errs, FieldError{Field: "scenario", Message: "适用场景不能为空"})
	}
	if req.Mode != "同步" && req.Mode != "异步" && req.Mode != "sync" && req.Mode != "async" {
		errs = append(errs, FieldError{Field: "mode", Message: "执行模式须为 同步/异步"})
	}
	if len(errs) > 0 {
		s.bad(c, "转换规则校验失败", errs...)
		return
	}
	if req.Config == nil {
		req.Config = map[string]any{}
	}
	row := ConversionRule{
		ID: newID("cv"), Name: strings.TrimSpace(req.Name), SourceFormat: req.SourceFormat,
		TargetFormat: req.TargetFormat, Scenario: req.Scenario, Mode: req.Mode,
		Status: "启用", Version: "v1.0", Config: rawJSON(req.Config), CreatedAt: time.Now().UTC(),
	}
	if err := s.db.Create(&row).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "MCP 协议转换", "新增转换规则", fmt.Sprintf("新增转换规则 %s（%s → %s）", row.ID, row.SourceFormat, row.TargetFormat), "通过", false)
	s.created(c, row)
}

type conversionTestReq struct {
	RuleID       string `json:"ruleId"`
	SourceFormat string `json:"sourceFormat"`
	TargetFormat string `json:"targetFormat"`
	Sample       string `json:"sample"`
}

type xmlKV struct {
	Key   string
	Value string
}

func parseXMLSample(sample string) ([]xmlKV, error) {
	dec := xml.NewDecoder(strings.NewReader(sample))
	stack := []string{}
	out := []xmlKV{}
	for {
		tok, err := dec.Token()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		switch t := tok.(type) {
		case xml.StartElement:
			stack = append(stack, t.Name.Local)
		case xml.EndElement:
			if len(stack) > 0 {
				stack = stack[:len(stack)-1]
			}
		case xml.CharData:
			text := strings.TrimSpace(string(t))
			if text != "" && len(stack) > 0 {
				out = append(out, xmlKV{Key: stack[len(stack)-1], Value: text})
			}
		}
	}
	if len(out) == 0 {
		return nil, fmt.Errorf("未解析到字段")
	}
	return out, nil
}

func xmlKVsToCSV(kvs []xmlKV) string {
	seen := map[string]bool{}
	keys := make([]string, 0, len(kvs))
	vals := map[string]string{}
	for _, kv := range kvs {
		if !seen[kv.Key] {
			seen[kv.Key] = true
			keys = append(keys, kv.Key)
		}
		vals[kv.Key] = kv.Value
	}
	buf := &bytes.Buffer{}
	w := csv.NewWriter(buf)
	_ = w.Write(keys)
	row := make([]string, 0, len(keys))
	for _, k := range keys {
		row = append(row, vals[k])
	}
	_ = w.Write(row)
	w.Flush()
	return strings.TrimRight(buf.String(), "\r\n")
}

func mapToCSV(m map[string]any) string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	buf := &bytes.Buffer{}
	w := csv.NewWriter(buf)
	_ = w.Write(keys)
	row := make([]string, 0, len(keys))
	for _, k := range keys {
		switch v := m[k].(type) {
		case string:
			row = append(row, v)
		case float64:
			row = append(row, fmt.Sprintf("%v", v))
		case bool:
			row = append(row, fmt.Sprintf("%v", v))
		default:
			b, _ := json.Marshal(v)
			row = append(row, string(b))
		}
	}
	_ = w.Write(row)
	w.Flush()
	return strings.TrimRight(buf.String(), "\r\n")
}

func convertSample(sourceFormat, targetFormat, sample string) (string, []string, bool) {
	src := strings.ToUpper(strings.TrimSpace(sourceFormat))
	tgt := strings.ToUpper(strings.TrimSpace(targetFormat))
	switch src {
	case "XML":
		kvs, err := parseXMLSample(sample)
		if err != nil {
			return "", []string{"sample", "解析失败：" + err.Error()}, false
		}
		switch tgt {
		case "CSV":
			return xmlKVsToCSV(kvs), []string{}, true
		case "JSON", "MQTT PAYLOAD", "MQTT":
			m := map[string]any{}
			order := []string{}
			for _, kv := range kvs {
				if _, exists := m[kv.Key]; !exists {
					order = append(order, kv.Key)
				}
				m[kv.Key] = kv.Value
			}
			b, _ := json.MarshalIndent(m, "", "  ")
			return string(b), []string{}, true
		default:
			return "", []string{"targetFormat:" + targetFormat}, false
		}
	case "JSON":
		var m map[string]any
		if err := json.Unmarshal([]byte(sample), &m); err != nil {
			return "", []string{"sample", "JSON 解析失败"}, false
		}
		switch tgt {
		case "CSV":
			return mapToCSV(m), []string{}, true
		case "JSON", "MQTT PAYLOAD", "MQTT":
			b, _ := json.MarshalIndent(m, "", "  ")
			return string(b), []string{}, true
		default:
			return "", []string{"targetFormat:" + targetFormat}, false
		}
	case "CSV":
		r := csv.NewReader(strings.NewReader(sample))
		records, err := r.ReadAll()
		if err != nil || len(records) < 1 {
			return "", []string{"sample", "CSV 解析失败"}, false
		}
		m := map[string]any{}
		if len(records) >= 2 {
			for i, h := range records[0] {
				if i < len(records[1]) {
					m[h] = records[1][i]
				}
			}
		}
		switch tgt {
		case "JSON", "MQTT PAYLOAD", "MQTT":
			b, _ := json.MarshalIndent(m, "", "  ")
			return string(b), []string{}, true
		case "CSV":
			return sample, []string{}, true
		default:
			return "", []string{"targetFormat:" + targetFormat}, false
		}
	default:
		return "", []string{"sourceFormat:" + sourceFormat}, false
	}
}

func (s *Server) handleTestConversion(c *gin.Context) {
	var req conversionTestReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.SourceFormat) == "" {
		errs = append(errs, FieldError{Field: "sourceFormat", Message: "源格式不能为空"})
	}
	if strings.TrimSpace(req.TargetFormat) == "" {
		errs = append(errs, FieldError{Field: "targetFormat", Message: "目标格式不能为空"})
	}
	if strings.TrimSpace(req.Sample) == "" {
		errs = append(errs, FieldError{Field: "sample", Message: "样例内容不能为空"})
	}
	if len(errs) > 0 {
		s.bad(c, "转换验证参数校验失败", errs...)
		return
	}
	start := time.Now()
	converted, missing, integrity := convertSample(req.SourceFormat, req.TargetFormat, req.Sample)
	latency := elapsedMs(start)
	ruleVersion := "v1.0"
	if req.RuleID != "" {
		var rule ConversionRule
		if err := s.db.Where("id = ?", req.RuleID).First(&rule).Error; err == nil {
			ruleVersion = rule.Version
		}
	}
	s.ok(c, gin.H{
		"converted":      converted,
		"missingFields":  missing,
		"fieldIntegrity": integrity,
		"latencyMs":      latency,
		"ruleVersion":    ruleVersion,
	})
}
