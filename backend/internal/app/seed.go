package app

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"gorm.io/datatypes"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func resolveSeedDir(configured string) string {
	candidates := []string{}
	if configured != "" {
		candidates = append(candidates, configured)
	}
	candidates = append(candidates,
		"data/seed",
		"../data/seed",
		"../../data/seed",
		"../../../data/seed",
		"backend/data/seed",
	)
	for _, c := range candidates {
		if st, err := os.Stat(filepath.Join(c, "manifest.json")); err == nil && !st.IsDir() {
			if abs, err := filepath.Abs(c); err == nil {
				return abs
			}
			return c
		}
	}
	return ""
}

func seedInsert(db *gorm.DB, value any) error {
	return db.Clauses(clause.OnConflict{DoNothing: true}).Create(value).Error
}

func readSeedJSON(dir, name string, dst any) error {
	raw, err := os.ReadFile(filepath.Join(dir, name))
	if err != nil {
		return fmt.Errorf("读取种子 %s 失败: %w", name, err)
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return fmt.Errorf("解析种子 %s 失败: %w", name, err)
	}
	return nil
}

type seedModel struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Vendor   string   `json:"vendor"`
	Modality string   `json:"modality"`
	Type     string   `json:"type"`
	Ctx      string   `json:"ctx"`
	TTFT     int      `json:"ttft"`
	TPS      float64  `json:"tps"`
	Uptime   float64  `json:"uptime"`
	Score    int      `json:"score"`
	Price    string   `json:"price"`
	Status   string   `json:"status"`
	Tags     []string `json:"tags"`
	ZDR      bool     `json:"zdr"`
	Desc     string   `json:"desc"`
}

type seedSupplier struct {
	ID      string  `json:"id"`
	Name    string  `json:"name"`
	Contact string  `json:"contact"`
	Models  int     `json:"models"`
	Policy  string  `json:"policy"`
	Status  string  `json:"status"`
	ZDR     string  `json:"zdr"`
	TTFT    int     `json:"ttft"`
	Uptime  float64 `json:"uptime"`
}

type seedAPIKey struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Scope   string `json:"scope"`
	Limit   string `json:"limit"`
	Status  string `json:"status"`
	Created string `json:"created"`
	Last    string `json:"last"`
	Owner   string `json:"owner"`
}

type seedIntent struct {
	Code   string `json:"code"`
	Name   string `json:"name"`
	Desc   string `json:"desc"`
	Target string `json:"target"`
	Backup string `json:"backup"`
	On     bool   `json:"on"`
}

type seedMcpTool struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Auth   string   `json:"auth"`
	Skills []string `json:"skills"`
	Status string   `json:"status"`
	Owner  string   `json:"owner"`
	Calls  string   `json:"calls"`
}

type seedA2AAgent struct {
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Ver    string   `json:"ver"`
	Skills []string `json:"skills"`
	Modal  string   `json:"modal"`
	Status string   `json:"status"`
}

type seedA2ATask struct {
	ID     string `json:"id"`
	From   string `json:"from"`
	To     string `json:"to"`
	Type   string `json:"type"`
	Status string `json:"status"`
	Cost   string `json:"cost"`
	Time   string `json:"time"`
}

type seedRole struct {
	Level int      `json:"level"`
	Menus []string `json:"menus"`
	Desc  string   `json:"desc"`
}

var vendorSupplier = map[string]string{
	"中国移动":  "cmcc-self",
	"农科智算":  "agri-tech",
	"生态伙伴A": "partner-a",
	"生态伙伴B": "partner-b",
	"开源生态":  "agri-tech",
}

var roleCodeByName = map[string]string{
	"平台管理员":          "platform_admin",
	"运营人员":           "ops",
	"应用开发者":          "developer",
	"访客":             "guest",
	"platform_admin": "platform_admin",
	"ops":            "ops",
	"developer":      "developer",
	"guest":          "guest",
}

var roleNameByCode = map[string]string{
	"platform_admin": "平台管理员",
	"ops":            "运营人员",
	"developer":      "应用开发者",
	"guest":          "访客",
}

func parseCallCount(raw string) int64 {
	clean := strings.ReplaceAll(raw, ",", "")
	clean = strings.TrimSpace(clean)
	if clean == "" {
		return 0
	}
	n, err := strconv.ParseInt(clean, 10, 64)
	if err != nil {
		return 0
	}
	return n
}

func parseLimitValue(raw string) (int64, string) {
	re := regexp.MustCompile(`([0-9]+)\s*万`)
	period := "day"
	if strings.Contains(raw, "月") {
		period = "month"
	} else if strings.Contains(raw, "总") {
		period = "total"
	}
	if m := re.FindStringSubmatch(raw); len(m) == 2 {
		n, _ := strconv.ParseInt(m[1], 10, 64)
		return n * 10000, period
	}
	digits := regexp.MustCompile(`[0-9]+`).FindString(raw)
	if digits != "" {
		n, _ := strconv.ParseInt(digits, 10, 64)
		return n, period
	}
	return 0, period
}

func deriveBillingMode(price string) string {
	switch {
	case strings.Contains(price, "/张"):
		return "按张"
	case strings.Contains(price, "/条"):
		return "按条"
	case strings.Contains(price, "/秒"):
		return "按秒"
	case strings.Contains(price, "/字符"):
		return "按次数"
	default:
		return "按Token"
	}
}

func deriveOutputModality(capType string) string {
	switch capType {
	case "图片生成":
		return "图像"
	case "视频生成":
		return "视频"
	case "语音合成":
		return "音频"
	case "嵌入式表示":
		return "向量"
	case "重排序":
		return "排序"
	default:
		return "文本"
	}
}

func gradeFor(score int) string {
	if score >= 90 {
		return "A"
	}
	if score >= 80 {
		return "B"
	}
	return "C"
}

func mapA2AStatus(raw string) string {
	switch raw {
	case "已完成":
		return "completed"
	case "执行中":
		return "working"
	case "已接收":
		return "submitted"
	case "失败":
		return "failed"
	case "已取消":
		return "canceled"
	case "submitted", "working", "completed", "failed", "canceled":
		return raw
	default:
		return "submitted"
	}
}

func parseCostTokens(raw string) (int64, int64) {
	re := regexp.MustCompile(`([0-9,]+)`)
	matches := re.FindAllString(raw, -1)
	if len(matches) >= 2 {
		a, _ := strconv.ParseInt(strings.ReplaceAll(matches[0], ",", ""), 10, 64)
		b, _ := strconv.ParseInt(strings.ReplaceAll(matches[1], ",", ""), 10, 64)
		return a, b
	}
	return 0, 0
}

func seedAll(db *gorm.DB, configuredSeedDir string) error {
	dir := resolveSeedDir(configuredSeedDir)
	if dir == "" {
		return fmt.Errorf("未找到 data/seed 种子目录")
	}
	now := time.Now().UTC()

	var suppliers []seedSupplier
	if err := readSeedJSON(dir, "suppliers.json", &suppliers); err != nil {
		return err
	}
	for i, sp := range suppliers {
		protocol := "开放接口协议（OpenAI 兼容）"
		if sp.Name == "生态伙伴B" {
			protocol = "火山引擎接口协议（视频生成）"
		}
		row := Supplier{
			ID:               sp.ID,
			Name:             sp.Name,
			Contact:          sp.Contact,
			ProtocolTemplate: protocol,
			Policy:           sp.Policy,
			ZDR:              sp.ZDR,
			Status:           sp.Status,
			Endpoint:         "https://api.example.com/v1",
			AuthMasked:       "Bearer ****",
			Models:           sp.Models,
			TTFTMs:           sp.TTFT,
			Uptime:           sp.Uptime,
			PriceStrategy:    "按 Token 动态定价",
			DemoData:         true,
			CreatedAt:        now.Add(-time.Duration(i+1) * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入供应商种子失败: %w", err)
		}
	}

	var models []seedModel
	if err := readSeedJSON(dir, "models.json", &models); err != nil {
		return err
	}
	for i, m := range models {
		supID := vendorSupplier[m.Vendor]
		if supID == "" {
			supID = "cmcc-self"
		}
		row := Model{
			ID:             m.ID,
			Name:           m.Name,
			Vendor:         m.Vendor,
			SupplierID:     supID,
			CapabilityType: m.Type,
			InputModality:  m.Modality,
			OutputModality: deriveOutputModality(m.Type),
			Modality:       m.Modality,
			ContextLen:     m.Ctx,
			Version:        "v1.0",
			Endpoint:       "https://api.example.com/v1/" + m.ID + "/chat/completions",
			BillingMode:    deriveBillingMode(m.Price),
			Price:          m.Price,
			Status:         m.Status,
			Tags:           rawJSON(m.Tags),
			ZDR:            m.ZDR,
			TTFTMs:         m.TTFT,
			TPS:            m.TPS,
			Uptime:         m.Uptime,
			Score:          m.Score,
			Grade:          gradeFor(m.Score),
			Description:    m.Desc,
			Pinned:         m.Score >= 94,
			DemoData:       true,
			StatusReason:   "",
			CreatedAt:      now.Add(-time.Duration(i+1) * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入模型种子失败: %w", err)
		}
		ver := ModelVersion{
			ID:        "ver-" + m.ID + "-v1.0",
			ModelID:   m.ID,
			Version:   "v1.0",
			Notes:     "演示基线版本",
			Status:    m.Status,
			CreatedAt: now.Add(-time.Duration(i+1) * time.Hour),
		}
		if err := seedInsert(db, &ver); err != nil {
			return fmt.Errorf("导入模型版本种子失败: %w", err)
		}
	}

	var keys []seedAPIKey
	if err := readSeedJSON(dir, "api_keys.json", &keys); err != nil {
		return err
	}
	for i, k := range keys {
		limit, period := parseLimitValue(k.Limit)
		prefix := maskKeyPrefix("demo-" + k.ID)
		created := now.AddDate(0, 0, -(30 + i*5))
		if t := parseTimeFlexible(k.Created); t != nil {
			created = *t
		}
		row := ApiKey{
			ID:             k.ID,
			Name:           k.Name,
			AppName:        k.Owner,
			KeyPrefix:      prefix,
			ScopeModels:    rawJSON([]string{k.Scope}),
			ScopeSuppliers: rawJSON([]string{"全部可信供应商"}),
			LimitType:      "token",
			LimitValue:     limit,
			Period:         period,
			Status:         k.Status,
			OwnerUser:      k.Owner,
			DemoData:       true,
			CreatedAt:      created,
		}
		if t := parseTimeFlexible(k.Last); t != nil {
			row.LastCalledAt = t
		}
		if k.Status == "停用" {
			if t := parseTimeFlexible(k.Last); t != nil {
				row.DisabledAt = t
			}
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入密钥种子失败: %w", err)
		}
	}

	var intents []seedIntent
	if err := readSeedJSON(dir, "intents.json", &intents); err != nil {
		return err
	}
	for _, in := range intents {
		row := Intent{
			Code:             in.Code,
			Name:             in.Name,
			Description:      in.Desc,
			TargetCapability: in.Target,
			BackupCapability: in.Backup,
			Enabled:          in.On,
			CreatedAt:        now.Add(-48 * time.Hour),
			UpdatedAt:        now.Add(-24 * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入意图种子失败: %w", err)
		}
	}

	var tools []seedMcpTool
	if err := readSeedJSON(dir, "mcp_tools.json", &tools); err != nil {
		return err
	}
	for i, t := range tools {
		lastErr := ""
		if t.Status == "不可用" {
			lastErr = "演示登记信息：端点当前不可用，可执行刷新重试"
		}
		hs := now.Add(-time.Duration(i+1) * time.Minute)
		row := McpTool{
			ID:              fmt.Sprintf("mcp-tool-%02d", i+1),
			Name:            t.Name,
			URL:             t.URL,
			AuthType:        t.Auth,
			OwnerUser:       t.Owner,
			Skills:          rawJSON(t.Skills),
			Status:          t.Status,
			Calls:           parseCallCount(t.Calls),
			LastError:       lastErr,
			LastHandshakeAt: &hs,
			HandshakeNote:   "演示登记端点，未发起外部网络调用",
			DemoData:        true,
			CreatedAt:       now.Add(-time.Duration(i+1) * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入 MCP 工具种子失败: %w", err)
		}
	}

	var agents []seedA2AAgent
	if err := readSeedJSON(dir, "a2a_agents.json", &agents); err != nil {
		return err
	}
	for i, a := range agents {
		modalParts := []string{}
		for _, p := range strings.Split(a.Modal, "/") {
			if p = strings.TrimSpace(p); p != "" {
				modalParts = append(modalParts, p)
			}
		}
		skillsCard := []map[string]string{}
		for _, sk := range a.Skills {
			skillsCard = append(skillsCard, map[string]string{"id": strings.ToLower(strings.ReplaceAll(sk, " ", "_")), "name": sk})
		}
		card := map[string]any{
			"name":               a.Name,
			"description":        a.Name + "（农业种植协同能力）",
			"version":            a.Ver,
			"url":                a.URL,
			"defaultInputModes":  []string{"text/plain", "application/json"},
			"defaultOutputModes": []string{"text/plain", "application/json"},
			"skills":             skillsCard,
			"capabilities":       map[string]any{"streaming": true, "pushNotifications": true},
		}
		disc := now.Add(-time.Duration(i+1) * 2 * time.Hour)
		row := A2AAgent{
			ID:               fmt.Sprintf("agent-%02d", i+1),
			Name:             a.Name,
			URL:              a.URL,
			Version:          a.Ver,
			Skills:           rawJSON(a.Skills),
			MessageTypes:     rawJSON(modalParts),
			Capability:       rawJSON(card),
			Status:           a.Status,
			AuthMasked:       "Bearer ****",
			LastDiscoveredAt: &disc,
			DemoData:         true,
			CreatedAt:        now.Add(-time.Duration(i+1) * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入 A2A 智能体种子失败: %w", err)
		}
	}

	var tasks []seedA2ATask
	if err := readSeedJSON(dir, "a2a_tasks.json", &tasks); err != nil {
		return err
	}
	for i, t := range tasks {
		inTok, outTok := parseCostTokens(t.Cost)
		created := now.Add(-time.Duration(i+1) * 20 * time.Minute)
		if tt := parseTimeFlexible("2026-12-24 " + t.Time); tt != nil {
			created = *tt
		}
		status := mapA2AStatus(t.Status)
		row := A2ATask{
			ID:           t.ID,
			FromAgent:    t.From,
			ToAgent:      t.To,
			MessageType:  t.Type,
			Content:      "演示协同任务（种子数据）",
			Status:       status,
			InputTokens:  inTok,
			OutputTokens: outTok,
			TotalTokens:  inTok + outTok,
			Timeline:     rawJSON([]map[string]string{{"status": status, "at": created.Format(time.RFC3339)}}),
			CreatedAt:    created,
			UpdatedAt:    created,
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入 A2A 任务种子失败: %w", err)
		}
	}

	var roles map[string]seedRole
	if err := readSeedJSON(dir, "roles.json", &roles); err != nil {
		return err
	}
	for name, r := range roles {
		code := roleCodeByName[name]
		if code == "" {
			code = name
		}
		menus := datatypes.JSON([]byte("null"))
		if r.Menus != nil {
			menus = rawJSON(r.Menus)
		}
		row := Role{
			Code:        code,
			Name:        name,
			Level:       r.Level,
			Description: r.Desc,
			Menus:       menus,
			CreatedAt:   now.Add(-72 * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入角色种子失败: %w", err)
		}
	}

	extraRaw, err := os.ReadFile(filepath.Join(dir, "prototype-extra.json"))
	if err != nil {
		return fmt.Errorf("读取补充种子失败: %w", err)
	}
	var extra map[string]json.RawMessage
	if err := json.Unmarshal(extraRaw, &extra); err != nil {
		return fmt.Errorf("解析补充种子失败: %w", err)
	}

	// 组织
	var orgs []struct {
		ID               string  `json:"id"`
		ParentID         *string `json:"parentId"`
		Name             string  `json:"name"`
		Type             string  `json:"type"`
		AdminUser        string  `json:"adminUser"`
		Members          int     `json:"members"`
		AuthorizedModels int     `json:"authorizedModels"`
		QuotaModels      int     `json:"quotaModels"`
		QuotaTokens      int64   `json:"quotaTokens"`
		Level            string  `json:"level"`
	}
	if raw, ok := extra["orgs"]; ok {
		if err := json.Unmarshal(raw, &orgs); err != nil {
			return err
		}
		for i, o := range orgs {
			row := Org{
				ID:               o.ID,
				ParentID:         o.ParentID,
				Name:             o.Name,
				Type:             o.Type,
				AdminUser:        o.AdminUser,
				Members:          o.Members,
				AuthorizedModels: o.AuthorizedModels,
				QuotaModels:      o.QuotaModels,
				QuotaTokens:      o.QuotaTokens,
				Level:            o.Level,
				CreatedAt:        now.Add(-time.Duration(10-i) * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入组织种子失败: %w", err)
			}
		}
	}

	// 成员
	var users []struct {
		Username    string   `json:"username"`
		DisplayName string   `json:"displayName"`
		OrgID       string   `json:"orgId"`
		Role        string   `json:"role"`
		UsageLevel  string   `json:"usageLevel"`
		ModelScope  []string `json:"modelScope"`
		Status      string   `json:"status"`
	}
	if raw, ok := extra["users"]; ok {
		if err := json.Unmarshal(raw, &users); err != nil {
			return err
		}
		for i, u := range users {
			row := Member{
				ID:          u.Username,
				Username:    u.Username,
				DisplayName: u.DisplayName,
				OrgID:       u.OrgID,
				Role:        u.Role,
				UsageLevel:  u.UsageLevel,
				ModelScope:  rawJSON(u.ModelScope),
				Status:      u.Status,
				CreatedAt:   now.Add(-time.Duration(20-i) * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入成员种子失败: %w", err)
			}
		}
	}

	// 权限矩阵
	var perms []struct {
		Capability    string `json:"capability"`
		PlatformAdmin string `json:"platform_admin"`
		Ops           string `json:"ops"`
		Developer     string `json:"developer"`
		Guest         string `json:"guest"`
	}
	if raw, ok := extra["permissions"]; ok {
		if err := json.Unmarshal(raw, &perms); err != nil {
			return err
		}
		for i, p := range perms {
			pairs := []struct {
				role string
				val  string
			}{
				{"platform_admin", p.PlatformAdmin},
				{"ops", p.Ops},
				{"developer", p.Developer},
				{"guest", p.Guest},
			}
			for _, pair := range pairs {
				row := RolePermission{RoleCode: pair.role, Capability: p.Capability, Permission: pair.val, Sort: i}
				if err := seedInsert(db, &row); err != nil {
					return fmt.Errorf("导入权限矩阵种子失败: %w", err)
				}
			}
		}
	}

	// MCP 模板
	var templates []struct {
		ID           string         `json:"id"`
		Name         string         `json:"name"`
		Scenario     string         `json:"scenario"`
		Kind         string         `json:"kind"`
		Version      string         `json:"version"`
		Description  string         `json:"description"`
		Config       map[string]any `json:"config"`
		Status       string         `json:"status"`
		VisibleScope string         `json:"visibleScope"`
	}
	if raw, ok := extra["mcpTemplates"]; ok {
		if err := json.Unmarshal(raw, &templates); err != nil {
			return err
		}
		for i, t := range templates {
			row := McpTemplate{
				ID:           t.ID,
				Name:         t.Name,
				Scenario:     t.Scenario,
				Kind:         t.Kind,
				Version:      t.Version,
				Description:  t.Description,
				Config:       rawJSON(t.Config),
				Status:       t.Status,
				VisibleScope: t.VisibleScope,
				CreatedAt:    now.Add(-time.Duration(15-i) * time.Hour),
			}
			if t.Kind == "custom" {
				row.OwnerUser = "当前用户"
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入模板种子失败: %w", err)
			}
		}
	}

	// MCP 凭据
	var creds []struct {
		ID           string   `json:"id"`
		AgentName    string   `json:"agentName"`
		CredPrefix   string   `json:"credPrefix"`
		ReadScope    []string `json:"readScope"`
		ExecuteScope []string `json:"executeScope"`
		Status       string   `json:"status"`
		RotatedAt    string   `json:"rotatedAt"`
	}
	if raw, ok := extra["mcpCredentials"]; ok {
		if err := json.Unmarshal(raw, &creds); err != nil {
			return err
		}
		for i, c := range creds {
			row := McpCredential{
				ID:           c.ID,
				AgentName:    c.AgentName,
				CredPrefix:   c.CredPrefix,
				ReadScope:    rawJSON(c.ReadScope),
				ExecuteScope: rawJSON(c.ExecuteScope),
				Status:       c.Status,
				RotatedAt:    c.RotatedAt,
				CreatedAt:    now.Add(-time.Duration(12-i) * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入凭据种子失败: %w", err)
			}
		}
	}

	// 转换规则
	var convs []struct {
		ID           string `json:"id"`
		Name         string `json:"name"`
		SourceFormat string `json:"sourceFormat"`
		TargetFormat string `json:"targetFormat"`
		Scenario     string `json:"scenario"`
		Mode         string `json:"mode"`
		Status       string `json:"status"`
		Version      string `json:"version"`
	}
	if raw, ok := extra["conversionRules"]; ok {
		if err := json.Unmarshal(raw, &convs); err != nil {
			return err
		}
		for i, c := range convs {
			row := ConversionRule{
				ID:           c.ID,
				Name:         c.Name,
				SourceFormat: c.SourceFormat,
				TargetFormat: c.TargetFormat,
				Scenario:     c.Scenario,
				Mode:         c.Mode,
				Status:       c.Status,
				Version:      c.Version,
				Config:       rawJSON(map[string]any{}),
				CreatedAt:    now.Add(-time.Duration(18-i) * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入转换规则种子失败: %w", err)
			}
		}
	}

	// 限流策略
	var policies []struct {
		Level     string `json:"level"`
		Name      string `json:"name"`
		RPM       *int   `json:"rpm"`
		TPM       *int   `json:"tpm"`
		AppliesTo string `json:"appliesTo"`
		IsSpecial bool   `json:"isSpecial"`
		Enabled   bool   `json:"enabled"`
		Note      string `json:"note"`
	}
	if raw, ok := extra["rateLimitPolicies"]; ok {
		if err := json.Unmarshal(raw, &policies); err != nil {
			return err
		}
		for i, p := range policies {
			row := RateLimitPolicy{
				ID:        "policy-" + strings.ToLower(p.Level),
				Level:     p.Level,
				Name:      p.Name,
				RPM:       p.RPM,
				TPM:       p.TPM,
				AppliesTo: p.AppliesTo,
				IsSpecial: p.IsSpecial,
				Target:    "",
				Enabled:   p.Enabled,
				Note:      p.Note,
				Sort:      i,
				CreatedAt: now.Add(-72 * time.Hour),
				UpdatedAt: now.Add(-24 * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入限流策略种子失败: %w", err)
			}
		}
	}

	// 探测调度 → 演示探测记录
	var schedules []struct {
		ModelID      string   `json:"modelId"`
		FrequencySec int      `json:"frequencySec"`
		Status       string   `json:"status"`
		Dimension    []string `json:"dimension"`
		Note         string   `json:"note"`
	}
	if raw, ok := extra["probeSchedules"]; ok {
		if err := json.Unmarshal(raw, &schedules); err != nil {
			return err
		}
		windows := []string{"30s", "1h", "1d"}
		for i, sch := range schedules {
			var m Model
			if err := db.Where("id = ?", sch.ModelID).First(&m).Error; err != nil {
				continue
			}
			for wi, w := range windows {
				row := Probe{
					ID:           fmt.Sprintf("probe-demo-%s-%s", sch.ModelID, w),
					ModelID:      sch.ModelID,
					Dimension:    rawJSON(sch.Dimension),
					FrequencySec: sch.FrequencySec,
					Window:       w,
					TTFTMs:       m.TTFTMs,
					E2EMs:        m.TTFTMs + 250 + wi*80,
					TPS:          m.TPS,
					Availability: m.Uptime,
					Source:       "demo",
					Status:       sch.Status,
					Error:        "",
					ProbedAt:     now.Add(-time.Duration(i+1+wi) * 2 * time.Minute),
					CreatedAt:    now.Add(-time.Duration(i+1+wi) * 2 * time.Minute),
				}
				if err := seedInsert(db, &row); err != nil {
					return fmt.Errorf("导入探测种子失败: %w", err)
				}
			}
		}
	}

	// 审批
	var approvals []struct {
		ID        string `json:"id"`
		Applicant string `json:"applicant"`
		OrgID     string `json:"orgId"`
		Scope     string `json:"scope"`
		Reason    string `json:"reason"`
		Status    string `json:"status"`
		CreatedAt string `json:"createdAt"`
	}
	if raw, ok := extra["approvals"]; ok {
		if err := json.Unmarshal(raw, &approvals); err != nil {
			return err
		}
		for i, a := range approvals {
			created := now.Add(-time.Duration(i+1) * 3 * time.Hour)
			if t := parseTimeFlexible(a.CreatedAt); t != nil {
				created = *t
			}
			row := Approval{
				ID:        a.ID,
				Applicant: a.Applicant,
				OrgID:     a.OrgID,
				Scope:     a.Scope,
				Reason:    a.Reason,
				Status:    a.Status,
				CreatedAt: created,
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入审批种子失败: %w", err)
			}
		}
	}

	// 审计
	var audits []struct {
		OccurredAt string `json:"occurredAt"`
		Actor      string `json:"actor"`
		Role       string `json:"role"`
		Module     string `json:"module"`
		Action     string `json:"action"`
		Content    string `json:"content"`
		Result     string `json:"result"`
	}
	if raw, ok := extra["audits"]; ok {
		if err := json.Unmarshal(raw, &audits); err != nil {
			return err
		}
		for i, a := range audits {
			occ := now.Add(-time.Duration(i+1) * 4 * time.Hour)
			if t := parseTimeFlexible(a.OccurredAt); t != nil {
				occ = *t
			}
			row := AuditEvent{
				ID:         fmt.Sprintf("audit-seed-%03d", i+1),
				OccurredAt: occ,
				Actor:      a.Actor,
				Role:       a.Role,
				Module:     a.Module,
				Action:     a.Action,
				Content:    a.Content,
				Result:     a.Result,
				RequestID:  fmt.Sprintf("req_seed_%03d", i+1),
				IP:         "10.0.0.10",
				Security:   a.Result == "驳回",
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入审计种子失败: %w", err)
			}
		}
	}

	// 部署
	var deployments []struct {
		ID        string `json:"id"`
		ServiceID string `json:"serviceId"`
		Name      string `json:"name"`
		Mode      string `json:"mode"`
		Order     string `json:"order"`
		Init      string `json:"init"`
		Status    string `json:"status"`
		Progress  int    `json:"progress"`
		CreatedAt string `json:"createdAt"`
	}
	if raw, ok := extra["deployments"]; ok {
		if err := json.Unmarshal(raw, &deployments); err != nil {
			return err
		}
		for _, d := range deployments {
			created := now.Add(-24 * time.Hour)
			if t := parseTimeFlexible(d.CreatedAt); t != nil {
				created = *t
			}
			var finished *time.Time
			if d.Status == "部署成功" {
				f := created.Add(15 * time.Minute)
				finished = &f
			}
			row := McpDeployment{
				ID:         d.ID,
				ServiceID:  d.ServiceID,
				Name:       d.Name,
				Mode:       d.Mode,
				Order:      d.Order,
				Init:       d.Init,
				InitConfig: rawJSON(map[string]any{}),
				Status:     d.Status,
				Progress:   d.Progress,
				Report:     rawJSON(map[string]any{"checks": []string{"资源与依赖校验通过", "部署编排完成"}}),
				CreatedAt:  created,
				FinishedAt: finished,
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入部署种子失败: %w", err)
			}
		}
	}

	// 告警
	var alerts []struct {
		ID             string   `json:"id"`
		Level          string   `json:"level"`
		Type           string   `json:"type"`
		Target         string   `json:"target"`
		Threshold      string   `json:"threshold"`
		Actual         string   `json:"actual"`
		Status         string   `json:"status"`
		NotifyChannels []string `json:"notifyChannels"`
		Handler        string   `json:"handler"`
		Resolution     string   `json:"resolution"`
		CreatedAt      string   `json:"createdAt"`
	}
	if raw, ok := extra["alerts"]; ok {
		if err := json.Unmarshal(raw, &alerts); err != nil {
			return err
		}
		for _, a := range alerts {
			created := now.Add(-2 * time.Hour)
			if t := parseTimeFlexible(a.CreatedAt); t != nil {
				created = *t
			}
			var handled *time.Time
			if a.Status == "已处置" {
				h := created.Add(10 * time.Minute)
				handled = &h
			}
			row := McpAlert{
				ID:             a.ID,
				Level:          a.Level,
				Type:           a.Type,
				Target:         a.Target,
				Threshold:      a.Threshold,
				Actual:         a.Actual,
				Status:         a.Status,
				NotifyChannels: rawJSON(a.NotifyChannels),
				Handler:        a.Handler,
				Resolution:     a.Resolution,
				CreatedAt:      created,
				HandledAt:      handled,
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入告警种子失败: %w", err)
			}
		}
	}

	// 编排
	var orchList []struct {
		ID     string           `json:"id"`
		Name   string           `json:"name"`
		Status string           `json:"status"`
		Nodes  []map[string]any `json:"nodes"`
		Edges  json.RawMessage  `json:"edges"`
	}
	if raw, ok := extra["orchestrations"]; ok {
		if err := json.Unmarshal(raw, &orchList); err != nil {
			return err
		}
		for _, o := range orchList {
			edges := normalizeSeedEdges(o.Edges)
			row := Orchestration{
				ID:        o.ID,
				Name:      o.Name,
				Nodes:     rawJSON(o.Nodes),
				Edges:     rawJSON(edges),
				Status:    o.Status,
				UpdatedBy: "平台管理员",
				CreatedAt: now.Add(-6 * time.Hour),
				UpdatedAt: now.Add(-2 * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入编排种子失败: %w", err)
			}
		}
	}

	// 路由偏好
	if raw, ok := extra["routePreference"]; ok {
		var rp struct {
			Name                  string   `json:"name"`
			IsDefault             bool     `json:"isDefault"`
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
		if err := json.Unmarshal(raw, &rp); err != nil {
			return err
		}
		row := RoutePreference{
			ID:                    "rp-default",
			Name:                  rp.Name,
			IsDefault:             rp.IsDefault,
			DefaultModel:          rp.DefaultModel,
			FallbackModel:         rp.FallbackModel,
			Strategy:              rp.Strategy,
			ProviderSort:          rp.ProviderSort,
			ParamOverrideDisabled: rp.ParamOverrideDisabled,
			CacheEnabled:          rp.CacheEnabled,
			ZDROnly:               rp.ZDROnly,
			DistillOnly:           rp.DistillOnly,
			ContentSafety:         rp.ContentSafety,
			WhitelistMode:         rp.WhitelistMode,
			Whitelist:             rawJSON(rp.Whitelist),
			Blacklist:             rawJSON(rp.Blacklist),
			UpdatedBy:             "平台管理员",
			CreatedAt:             now.Add(-48 * time.Hour),
			UpdatedAt:             now.Add(-24 * time.Hour),
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入路由偏好种子失败: %w", err)
		}
	}

	// 关键配置
	var configs []struct {
		Key          string          `json:"key"`
		Value        json.RawMessage `json:"value"`
		Category     string          `json:"category"`
		Description  string          `json:"description"`
		ChangePolicy string          `json:"changePolicy"`
	}
	if raw, ok := extra["systemConfigs"]; ok {
		if err := json.Unmarshal(raw, &configs); err != nil {
			return err
		}
		for i, cfg := range configs {
			row := SystemConfig{
				Key:          cfg.Key,
				Value:        datatypes.JSON(cfg.Value),
				Category:     cfg.Category,
				Description:  cfg.Description,
				ChangePolicy: cfg.ChangePolicy,
				UpdatedBy:    "平台管理员",
				Sort:         i,
				CreatedAt:    now.Add(-72 * time.Hour),
				UpdatedAt:    now.Add(-24 * time.Hour),
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入配置种子失败: %w", err)
			}
		}
	}
	extraConfigs := []SystemConfig{
		{Key: "eval_single_dim_floor", Value: datatypes.JSON("60"), Category: "评估阈值", Description: "单维低于该值触发下架评审", ChangePolicy: "审核后生效", UpdatedBy: "平台管理员", Sort: 20, CreatedAt: now.Add(-72 * time.Hour), UpdatedAt: now.Add(-24 * time.Hour)},
		{Key: "eval_grade_a_threshold", Value: datatypes.JSON("90"), Category: "评估阈值", Description: "综合评分 A 级阈值", ChangePolicy: "审核后生效", UpdatedBy: "平台管理员", Sort: 21, CreatedAt: now.Add(-72 * time.Hour), UpdatedAt: now.Add(-24 * time.Hour)},
		{Key: "content_safety_enabled", Value: datatypes.JSON("true"), Category: "内容安全", Description: "输入输出内容安全提示开关", ChangePolicy: "即时生效并留痕", UpdatedBy: "平台管理员", Sort: 22, CreatedAt: now.Add(-72 * time.Hour), UpdatedAt: now.Add(-24 * time.Hour)},
	}
	for i := range extraConfigs {
		if err := seedInsert(db, &extraConfigs[i]); err != nil {
			return fmt.Errorf("导入补充配置失败: %w", err)
		}
	}

	if err := seedSupplement(db, now); err != nil {
		return err
	}
	return nil
}

func normalizeSeedEdges(raw json.RawMessage) []map[string]string {
	out := []map[string]string{}
	var stringEdges [][]string
	if err := json.Unmarshal(raw, &stringEdges); err == nil {
		for _, e := range stringEdges {
			if len(e) >= 2 {
				out = append(out, map[string]string{"from": e[0], "to": e[1]})
			}
		}
		return out
	}
	var objEdges []map[string]string
	if err := json.Unmarshal(raw, &objEdges); err == nil {
		return objEdges
	}
	return out
}

func seedSupplement(db *gorm.DB, now time.Time) error {
	resources := []McpResource{
		{ID: "res-model-01", Name: "农业大模型 72B", Kind: "model", Protocol: "开放接口协议（OpenAI 兼容）", Address: "https://api.example.com/v1/moma-agri-72b", Version: "v1.0", Capability: rawJSON(map[string]any{"modalities": []string{"文本"}, "contextLen": "128K"}), Status: "可用", CreatedAt: now.Add(-30 * time.Hour)},
		{ID: "res-agent-01", Name: "植保决策智能体", Kind: "agent", Protocol: "A2A", Address: "https://agri.example.com/a2a/plant-protection", Version: "1.0.0", Capability: rawJSON(map[string]any{"skills": []string{"施药方案生成", "防治阈值判断"}}), Status: "可用", CreatedAt: now.Add(-28 * time.Hour)},
		{ID: "res-tool-01", Name: "土壤墒情查询工具", Kind: "tool", Protocol: "MCP", Address: "mcp://agri.soil/sse", Version: "2025-03-26", Capability: rawJSON(map[string]any{"skills": []string{"get_soil_moisture", "list_plots"}}), Status: "可用", CreatedAt: now.Add(-26 * time.Hour)},
		{ID: "res-model-02", Name: "作物长势分析 13B", Kind: "model", Protocol: "开放接口协议（OpenAI 兼容）", Address: "https://api.example.com/v1/agri-crop-13b", Version: "v1.0", Capability: rawJSON(map[string]any{"modalities": []string{"文本"}, "contextLen": "64K"}), Status: "可用", CreatedAt: now.Add(-24 * time.Hour)},
	}
	for i := range resources {
		if err := seedInsert(db, &resources[i]); err != nil {
			return fmt.Errorf("导入资源种子失败: %w", err)
		}
	}

	rp := McpRoutePolicy{
		ID:           "default",
		Strategy:     "weighted",
		CacheEnabled: true,
		CacheTtlSec:  300,
		Nodes:        rawJSON([]map[string]any{{"id": "node-01", "load": 62, "weight": 0.3}, {"id": "node-02", "load": 58, "weight": 0.25}, {"id": "node-03", "load": 44, "weight": 0.2}}),
		UpdatedAt:    now.Add(-12 * time.Hour),
	}
	if err := seedInsert(db, &rp); err != nil {
		return fmt.Errorf("导入 MCP 路由策略失败: %w", err)
	}

	services := []McpServer{
		{ID: "svc-miaoqing", TemplateID: "tpl-rice-seedling", Name: "苗情监测智能体服务", Version: "v2.1", Instances: 50, Spec: rawJSON(map[string]any{"cpu": 4, "memory": "8Gi"}), Status: "运行中", CreatedAt: now.Add(-48 * time.Hour)},
		{ID: "svc-chongqing", TemplateID: "tpl-pest-monitor", Name: "虫情监测智能体服务", Version: "v3.0", Instances: 50, Spec: rawJSON(map[string]any{"cpu": 4, "memory": "8Gi"}), Status: "灰度升级中", CreatedAt: now.Add(-36 * time.Hour)},
		{ID: "svc-greenhouse", TemplateID: "tpl-tomato-water", Name: "温室水肥管理服务", Version: "v1.8", Instances: 8, Spec: rawJSON(map[string]any{"cpu": 2, "memory": "4Gi"}), Status: "运行中", CreatedAt: now.Add(-30 * time.Hour)},
		{ID: "svc-weather", TemplateID: "tpl-typhoon", Name: "气象预警服务", Version: "v1.5", Instances: 4, Spec: rawJSON(map[string]any{"cpu": 2, "memory": "4Gi"}), Status: "运行中", CreatedAt: now.Add(-24 * time.Hour)},
	}
	for i := range services {
		if err := seedInsert(db, &services[i]); err != nil {
			return fmt.Errorf("导入 MCP 服务失败: %w", err)
		}
	}

	micros := []Microservice{
		{ID: "ms-01", Plane: "控制面", Service: "routing-policy-service", Duty: "策略与路由中心，负责路由权重计算、API Key 策略下发与配置变更", Sort: 1},
		{ID: "ms-02", Plane: "控制面", Service: "account-resource-service", Duty: "账号管理、资源 Endpoint 注册、全局流控配置与供应商管理", Sort: 2},
		{ID: "ms-03", Plane: "控制面", Service: "billing-service", Duty: "异步对账与花销统计", Sort: 3},
		{ID: "ms-04", Plane: "控制面", Service: "portal-experience-service", Duty: "模型试用台、用户偏好设置与接入文档", Sort: 4},
		{ID: "ms-05", Plane: "控制面", Service: "ops-audit-service", Duty: "风控封禁、并发等级调整、请求抽样审计", Sort: 5},
		{ID: "ms-06", Plane: "数据面", Service: "region-gateway-service", Duty: "无状态身份验证、IP 黑名单防护、限流拦截", Sort: 6},
		{ID: "ms-07", Plane: "数据面", Service: "routing-inference-engine", Duty: "意图解析、毫秒级查路由表决策、协议转换与长连接池管理", Sort: 7},
		{ID: "ms-08", Plane: "数据面", Service: "llm-classification-service", Duty: "一级路由（智能体路由）、二级路由（模型路由）", Sort: 8},
		{ID: "ms-09", Plane: "数据面", Service: "llm-gaf-service", Duty: "文本/图片/音频/视频多模态内容安全审核", Sort: 9},
		{ID: "ms-10", Plane: "数据面", Service: "data-access-service", Duty: "文件预处理（PDF/图片）与语义缓存读写", Sort: 10},
		{ID: "ms-11", Plane: "数据面", Service: "telemetry-metering-agent", Duty: "度量与计费消息上报", Sort: 11},
	}
	for i := range micros {
		if err := seedInsert(db, &micros[i]); err != nil {
			return fmt.Errorf("导入微服务种子失败: %w", err)
		}
	}

	// 使用统计：最近 30 天按模型生成演示数据，首页/运营看板/导出同源。
	usageModels := []string{"moma-agri-72b", "moma-agri-vl", "agri-crop-13b", "moma-asr"}
	for d := 29; d >= 0; d-- {
		day := now.AddDate(0, 0, -d).Format("2006-01-02")
		for mi, mid := range usageModels {
			var m Model
			_ = db.Where("id = ?", mid).First(&m).Error
			baseCalls := int64(1600 + mi*900 + (29-d)*70)
			success := baseCalls - int64((d+mi)%7)
			inTok := baseCalls * int64(110+mi*20)
			outTok := baseCalls * int64(70+mi*12)
			row := UsageStat{
				ID:           day + "-" + mid,
				Day:          day,
				ModelID:      mid,
				SupplierID:   m.SupplierID,
				Calls:        baseCalls,
				SuccessCalls: success,
				InputTokens:  inTok,
				OutputTokens: outTok,
				Credits:      float64(baseCalls) * (0.018 + float64(mi)*0.004),
				Images:       int64((d + mi) % 5),
				Videos:       int64((d + mi) % 3),
				DemoData:     true,
			}
			if err := seedInsert(db, &row); err != nil {
				return fmt.Errorf("导入使用统计种子失败: %w", err)
			}
		}
	}

	logModels := []struct {
		model string
		ttft  int
		tps   float64
		tok   int64
		key   string
	}{
		{"moma-agri-72b", 186, 68, 1280, "sk-****od-01"},
		{"moma-agri-vl", 242, 52, 960, "sk-****st-02"},
		{"agri-crop-13b", 142, 96, 720, "sk-****ch-03"},
		{"moma-agri-72b", 191, 65, 1540, "sk-****od-01"},
		{"moma-asr", 95, 120, 640, "sk-****st-02"},
		{"agri-crop-13b", 149, 92, 810, "sk-****ch-03"},
	}
	for i, l := range logModels {
		occ := now.Add(-time.Duration(i+1) * 7 * time.Minute)
		row := CallLog{
			ID:          fmt.Sprintf("call-demo-%03d", i+1),
			OccurredAt:  occ,
			KeyID:       l.key,
			ModelID:     l.model,
			TTFTMs:      l.ttft,
			TPS:         l.tps,
			TotalTokens: l.tok,
			Credits:     float64(l.tok) * 0.00002,
			Status:      "成功",
		}
		if err := seedInsert(db, &row); err != nil {
			return fmt.Errorf("导入调用日志种子失败: %w", err)
		}
	}

	hits := []RateLimitHit{
		{ID: "hit-demo-001", OccurredAt: now.Add(-12 * time.Minute), Target: "L1 · 访客", Dimension: "RPM", Current: 21, Limit: 20, RetryAfterSec: 48},
		{ID: "hit-demo-002", OccurredAt: now.Add(-4 * time.Minute), Target: "L2 · 基础", Dimension: "TPM", Current: 51200, Limit: 50000, RetryAfterSec: 32},
	}
	for i := range hits {
		if err := seedInsert(db, &hits[i]); err != nil {
			return fmt.Errorf("导入限流命中种子失败: %w", err)
		}
	}
	return nil
}
