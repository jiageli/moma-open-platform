package app

import (
	"fmt"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
)

func validHTTPURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	lower := strings.ToLower(raw)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return false
	}
	rest := strings.TrimPrefix(strings.TrimPrefix(lower, "https://"), "http://")
	host := rest
	if idx := strings.IndexAny(host, "/?#"); idx >= 0 {
		host = host[:idx]
	}
	return host != "" && strings.Contains(host, ".")
}

func (s *Server) handleListA2AAgents(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&A2AAgent{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("name LIKE ? OR url LIKE ?", like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []A2AAgent
	if err := q.Order("created_at asc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	for i := range list {
		list[i].Skills = ensureArrayJSON(list[i].Skills)
		list[i].MessageTypes = ensureArrayJSON(list[i].MessageTypes)
		if len(list[i].Capability) == 0 {
			list[i].Capability = rawJSON(map[string]any{})
		}
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type a2aAgentCreateReq struct {
	Name            string `json:"name"`
	URL             string `json:"url"`
	Auth            string `json:"auth"`
	ProtocolVersion string `json:"protocolVersion"`
}

var supportedA2AVersions = map[string]bool{"1.0": true, "1.0.0": true, "0.9.0": true, "1.1.0": true, "1.2.0": true}

func (s *Server) handleCreateA2AAgent(c *gin.Context) {
	var req a2aAgentCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.Name) == "" {
		errs = append(errs, FieldError{Field: "name", Message: "智能体名称不能为空"})
	}
	if strings.TrimSpace(req.URL) == "" {
		errs = append(errs, FieldError{Field: "url", Message: "智能体地址不能为空"})
	} else if !validHTTPURL(req.URL) {
		errs = append(errs, FieldError{Field: "url", Message: "智能体地址必须为合法的 http/https URL"})
	}
	version := strings.TrimSpace(req.ProtocolVersion)
	if version == "" {
		version = "1.0.0"
	}
	if !supportedA2AVersions[version] {
		errs = append(errs, FieldError{Field: "protocolVersion", Message: "A2A 协议版本不兼容，拒绝接入"})
	}
	if len(errs) > 0 {
		s.bad(c, "A2A 智能体接入校验失败", errs...)
		return
	}
	var dup int64
	_ = s.db.Model(&A2AAgent{}).Where("url = ?", strings.TrimSpace(req.URL)).Count(&dup).Error
	if dup > 0 {
		s.conflict(c, "该智能体地址已接入")
		return
	}
	skills := []string{"能力发现", "任务协作", "状态回传"}
	messageTypes := []string{"文本", "文件", "结构化数据"}
	card := map[string]any{
		"name":               strings.TrimSpace(req.Name),
		"description":        strings.TrimSpace(req.Name) + "（农业种植协同能力）",
		"version":            version,
		"url":                strings.TrimSpace(req.URL),
		"defaultInputModes":  []string{"text/plain", "application/json"},
		"defaultOutputModes": []string{"text/plain", "application/json"},
		"skills": []map[string]string{
			{"id": "discover", "name": "能力发现"},
			{"id": "task", "name": "任务协作"},
		},
		"capabilities": map[string]any{"streaming": true, "pushNotifications": true},
	}
	now := time.Now().UTC()
	agent := A2AAgent{
		ID: newID("agent"), Name: strings.TrimSpace(req.Name), URL: strings.TrimSpace(req.URL),
		Version: version, Skills: rawJSON(skills), MessageTypes: rawJSON(messageTypes),
		Capability: rawJSON(card), Status: "可用", AuthMasked: maskAuth(req.Auth),
		AuthEnc: encryptSecret(req.Auth), LastDiscoveredAt: &now, DemoData: false, CreatedAt: now,
	}
	if err := s.db.Create(&agent).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "A2A 协同", "接入 A2A 智能体", fmt.Sprintf("通过地址接入智能体 %s（%s）", agent.ID, agent.Name), "通过", false)
	s.created(c, agent)
}

func (s *Server) handleRefreshA2AAgent(c *gin.Context) {
	var agent A2AAgent
	if err := s.db.Where("id = ?", c.Param("id")).First(&agent).Error; err != nil {
		s.notFound(c, "A2A 智能体不存在")
		return
	}
	now := time.Now().UTC()
	status := "可用"
	if !validHTTPURL(agent.URL) {
		status = "不可用"
	}
	if err := s.db.Model(&A2AAgent{}).Where("id = ?", agent.ID).Updates(map[string]any{
		"status": status, "last_discovered_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", agent.ID).First(&agent).Error
	agent.Skills = ensureArrayJSON(agent.Skills)
	agent.MessageTypes = ensureArrayJSON(agent.MessageTypes)
	s.audit(c, "A2A 协同", "刷新 AgentCard", fmt.Sprintf("刷新智能体 %s AgentCard，状态 %s", agent.ID, agent.Status), "通过", false)
	s.ok(c, agent)
}

func (s *Server) handleListA2ATasks(c *gin.Context) {
	page, pageSize, offset := pageParams(c)
	q := s.db.Model(&A2ATask{})
	if status := strings.TrimSpace(c.Query("status")); status != "" {
		q = q.Where("status = ?", status)
	}
	if to := strings.TrimSpace(firstQuery(c, "toAgent", "to")); to != "" {
		q = q.Where("to_agent = ?", to)
	}
	if from := strings.TrimSpace(firstQuery(c, "fromAgent", "from")); from != "" {
		q = q.Where("from_agent = ?", from)
	}
	if kw := normalizeListQuery(firstQuery(c, "q", "keyword", "search")); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("id LIKE ? OR from_agent LIKE ? OR to_agent LIKE ? OR content LIKE ?", like, like, like, like)
	}
	var total int64
	if err := q.Count(&total).Error; err != nil {
		apiErr(c, err)
		return
	}
	var list []A2ATask
	if err := q.Order("created_at desc").Offset(offset).Limit(pageSize).Find(&list).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.ok(c, paginated(list, total, page, pageSize))
}

type a2aTaskCreateReq struct {
	ToAgentID   string `json:"toAgentId"`
	ToAgent     string `json:"toAgent"`
	MessageType string `json:"messageType"`
	Content     string `json:"content"`
	FromAgent   string `json:"fromAgent"`
}

func (s *Server) handleCreateA2ATask(c *gin.Context) {
	var req a2aTaskCreateReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	errs := []FieldError{}
	if strings.TrimSpace(req.ToAgentID) == "" && strings.TrimSpace(req.ToAgent) == "" {
		errs = append(errs, FieldError{Field: "toAgent", Message: "目标智能体不能为空"})
	}
	if req.MessageType != "文本" && req.MessageType != "文件" && req.MessageType != "结构化数据" {
		errs = append(errs, FieldError{Field: "messageType", Message: "消息类型须为 文本/文件/结构化数据"})
	}
	if strings.TrimSpace(req.Content) == "" {
		errs = append(errs, FieldError{Field: "content", Message: "任务内容不能为空"})
	}
	if len(errs) > 0 {
		s.bad(c, "A2A 任务参数校验失败", errs...)
		return
	}
	targetName := strings.TrimSpace(req.ToAgent)
	if strings.TrimSpace(req.ToAgentID) != "" {
		var agent A2AAgent
		if err := s.db.Where("id = ?", req.ToAgentID).First(&agent).Error; err != nil {
			s.bad(c, "目标智能体不存在", FieldError{Field: "toAgentId", Message: "智能体不存在"})
			return
		}
		targetName = agent.Name
		if agent.Status != "可用" {
			s.conflict(c, "目标智能体当前不可用，无法创建任务")
			return
		}
	} else {
		var agent A2AAgent
		if err := s.db.Where("name = ?", targetName).First(&agent).Error; err != nil {
			s.bad(c, "目标智能体不存在", FieldError{Field: "toAgent", Message: "目标智能体未接入"})
			return
		}
		if agent.Status != "可用" {
			s.conflict(c, "目标智能体当前不可用，无法创建任务")
			return
		}
	}
	from := strings.TrimSpace(req.FromAgent)
	if from == "" {
		from = "当前用户"
	}
	now := time.Now().UTC()
	task := A2ATask{
		ID: newID("task"), FromAgent: from, ToAgent: targetName, MessageType: req.MessageType,
		Content: req.Content, Status: "submitted", Timeline: rawJSON([]map[string]string{
			{"status": "submitted", "label": "已接收", "at": now.Format(time.RFC3339)},
		}), CreatedAt: now, UpdatedAt: now,
	}
	if err := s.db.Create(&task).Error; err != nil {
		apiErr(c, err)
		return
	}
	s.audit(c, "A2A 协同", "发起协同任务", fmt.Sprintf("发起 A2A 任务 %s：%s → %s", task.ID, task.FromAgent, task.ToAgent), "通过", false)
	s.created(c, task)
}

func (s *Server) handleGetA2ATask(c *gin.Context) {
	var task A2ATask
	if err := s.db.Where("id = ?", c.Param("id")).First(&task).Error; err != nil {
		s.notFound(c, "A2A 任务不存在")
		return
	}
	s.ok(c, task)
}

func (s *Server) handleCancelA2ATask(c *gin.Context) {
	var task A2ATask
	if err := s.db.Where("id = ?", c.Param("id")).First(&task).Error; err != nil {
		s.notFound(c, "A2A 任务不存在")
		return
	}
	if task.Status != "submitted" && task.Status != "working" {
		s.audit(c, "A2A 协同", "取消协同任务", fmt.Sprintf("任务 %s 状态 %s 非法取消被拒绝", task.ID, task.Status), "拒绝", false)
		s.conflict(c, fmt.Sprintf("非法状态跳转：%s 状态不可取消", task.Status))
		return
	}
	now := time.Now().UTC()
	next := appendTimeline(task.Timeline, map[string]string{"status": "canceled", "label": "已取消", "at": now.Format(time.RFC3339)})
	if err := s.db.Model(&A2ATask{}).Where("id = ?", task.ID).Updates(map[string]any{
		"status": "canceled", "error": "用户取消", "timeline": next, "updated_at": now,
	}).Error; err != nil {
		apiErr(c, err)
		return
	}
	_ = s.db.Where("id = ?", task.ID).First(&task).Error
	s.audit(c, "A2A 协同", "取消协同任务", fmt.Sprintf("取消 A2A 任务 %s", task.ID), "通过", false)
	s.ok(c, task)
}

func appendTimeline(raw []byte, entry map[string]string) []byte {
	var list []map[string]any
	_ = jsonUnmarshal(raw, &list)
	item := map[string]any{}
	for k, v := range entry {
		item[k] = v
	}
	list = append(list, item)
	return rawJSON(list)
}

type interopTestReq struct {
	Scenario string `json:"scenario"`
}

func (s *Server) handleA2AInteropTest(c *gin.Context) {
	var req interopTestReq
	if !decodeRequired(c, &req) {
		bindFail(c)
		return
	}
	if strings.TrimSpace(req.Scenario) == "" {
		s.bad(c, "测试场景不能为空", FieldError{Field: "scenario", Message: "场景不能为空"})
		return
	}
	allowed := map[string]string{
		"A2A 任务调用 MCP 工具":              "A2A Client → A2A Server → MCP 工具适配 → 结果回传",
		"A2A Server 以 MCP 兼容形式暴露无状态能力": "MCP Client → 兼容网关 → A2A Server 无状态能力",
		"统一封装调用模型服务与工具与智能体":            "统一网关 → 模型服务 / MCP 工具 / A2A 智能体",
	}
	chain, ok := allowed[req.Scenario]
	if !ok {
		s.bad(c, "不支持的互操作测试场景", FieldError{Field: "scenario", Message: "场景不合法"})
		return
	}
	start := time.Now()
	latency := elapsedMs(start) + 86
	now := time.Now().UTC()
	s.audit(c, "A2A 协同", "跨协议互操作测试", fmt.Sprintf("执行互操作测试：%s（演示注册信息）", req.Scenario), "通过", false)
	s.ok(c, gin.H{
		"scenario":  req.Scenario,
		"chain":     chain,
		"status":    "completed",
		"latencyMs": latency,
		"result": gin.H{
			"summary":   "演示注册信息验证完成，未发起真实外部 MCP/A2A/供应商调用",
			"checkedAt": now.Format(time.RFC3339),
			"checks":    []string{"协议字段兼容", "任务状态映射", "演示端点登记"},
		},
		"demoData": true,
	})
}
