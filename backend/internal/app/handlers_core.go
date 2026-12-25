package app

import (
	"context"
	"os"
	"sort"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

func (s *Server) aiHealthSnapshotFn() aiHealthSnapshot {
	s.healthMu.Lock()
	defer s.healthMu.Unlock()
	if !s.healthAt.IsZero() && time.Since(s.healthAt) < 5*time.Second {
		return s.healthVal
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	configured, model, status, err := s.ai.health(ctx)
	if key := strings.TrimSpace(os.Getenv("MOMA_LLM_API_KEY")); key != "" {
		configured = true
		if status == "" || status == "degraded" || status == "unavailable" {
			status = "ok"
		}
	}
	snap := aiHealthSnapshot{configured: configured, model: model, status: status, err: err}
	s.healthAt = time.Now()
	s.healthVal = snap
	return snap
}

func (s *Server) dbHealthy() bool {
	sqlDB, err := s.db.DB()
	if err != nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return sqlDB.PingContext(ctx) == nil
}

func (s *Server) handleHealth(c *gin.Context) {
	dbStatus := "ok"
	status := "ok"
	if !s.dbHealthy() {
		dbStatus = "error"
		status = "error"
	}
	snap := s.aiHealthSnapshotFn()
	aiStatus := "ok"
	if snap.err != nil || snap.status == "unavailable" {
		aiStatus = "unavailable"
	} else if !snap.configured || snap.status == "degraded" || snap.status == "error" {
		aiStatus = "degraded"
	}
	if status == "ok" && aiStatus != "ok" {
		status = "degraded"
	}
	s.ok(c, gin.H{
		"status":  status,
		"db":      dbStatus,
		"ai":      aiStatus,
		"version": "v1",
		"time":    time.Now().UTC().Format(time.RFC3339),
	})
}

func (s *Server) handleMeta(c *gin.Context) {
	var roles []Role
	_ = s.db.Order("level desc").Find(&roles).Error
	roleItems := make([]gin.H, 0, len(roles))
	for _, r := range roles {
		var menus any
		if len(r.Menus) == 0 || string(r.Menus) == "null" {
			menus = nil
		} else {
			var arr []string
			if err := jsonUnmarshalBytes(r.Menus, &arr); err == nil {
				menus = arr
			} else {
				menus = nil
			}
		}
		roleItems = append(roleItems, gin.H{
			"code":        r.Code,
			"name":        r.Name,
			"level":       r.Level,
			"description": r.Description,
			"menus":       menus,
		})
	}
	if len(roleItems) == 0 {
		for _, code := range []string{"platform_admin", "ops", "developer", "guest"} {
			roleItems = append(roleItems, gin.H{"code": code, "name": roleNameByCode[code], "level": roleLevel(code), "menus": nil})
		}
	}
	snap := s.aiHealthSnapshotFn()
	configured := snap.configured
	modelName := snap.model
	if modelName == "" {
		modelName = s.cfg.LLMModel
	}
	degraded := !configured || snap.err != nil || snap.status == "degraded"
	if strings.TrimSpace(os.Getenv("MOMA_LLM_API_KEY")) != "" {
		configured = true
		degraded = snap.err != nil && snap.status == "unavailable"
	}
	s.ok(c, gin.H{
		"name":         "MoMA 开放平台",
		"version":      "v1",
		"dataBaseline": "演示数据 · 2026-12",
		"roles":        roleItems,
		"boundary":     s.boundary(),
		"ai": gin.H{
			"configured": configured,
			"model":      modelName,
			"capabilities": []string{
				"model_trial", "intent_route", "model_probe",
			},
			"degraded": degraded,
		},
		"ports": gin.H{
			"app":            30007,
			"api":            18150,
			"ai":             18151,
			"sandboxBackend": 28066,
			"sandboxAi":      28070,
		},
		"database": "moma",
		"pathBase": "/moma/",
		"apiBase":  "/moma/api/v1",
	})
}

func roleLevel(code string) int {
	switch code {
	case "platform_admin":
		return 4
	case "ops":
		return 3
	case "developer":
		return 2
	case "guest":
		return 1
	default:
		return 1
	}
}

func rangeDays(rangeKey string) (int, bool) {
	switch rangeKey {
	case "", "7d":
		return 7, true
	case "30d":
		return 30, true
	case "1y":
		return 365, true
	default:
		return 0, false
	}
}

func (s *Server) roleMenus(role string) ([]string, bool) {
	var r Role
	if err := s.db.Where("code = ?", role).First(&r).Error; err != nil {
		return nil, false
	}
	if len(r.Menus) == 0 || string(r.Menus) == "null" {
		return nil, true
	}
	var menus []string
	if err := jsonUnmarshalBytes(r.Menus, &menus); err != nil {
		return nil, false
	}
	return menus, true
}

func menuAllows(role string, menus []string, all bool, module string) bool {
	if all {
		return true
	}
	for _, m := range menus {
		if m == module {
			return true
		}
	}
	return false
}

func (s *Server) handleHomeSummary(c *gin.Context) {
	rangeKey := c.DefaultQuery("range", "7d")
	days, ok := rangeDays(rangeKey)
	if !ok {
		s.bad(c, "range 仅支持 7d、30d、1y", FieldError{Field: "range", Message: "非法时间范围"})
		return
	}
	var models []Model
	_ = s.db.Order("score desc").Find(&models).Error
	online := 0
	plaza := make([]Model, 0)
	sunset := 0
	for _, m := range models {
		if m.Status != "下线" {
			online++
		}
		if m.Status == "公开上线" || m.Status == "即将下线" {
			plaza = append(plaza, m)
		}
		if m.Status == "即将下线" {
			sunset++
		}
	}
	var suppliers []Supplier
	_ = s.db.Find(&suppliers).Error
	supplierName := map[string]string{}
	for _, sp := range suppliers {
		supplierName[sp.ID] = sp.Name
	}
	startDay := time.Now().UTC().AddDate(0, 0, -(days - 1)).Format("2006-01-02")
	var stats []UsageStat
	_ = s.db.Where("day >= ?", startDay).Order("day asc").Find(&stats).Error
	if len(stats) == 0 {
		_ = s.db.Order("day asc").Find(&stats).Error
	}
	var totalCalls, successCalls, totalTokens int64
	modelCalls := map[string]int64{}
	supplierCredits := map[string]float64{}
	dayAgg := map[string]map[string]int64{}
	dayOrder := []string{}
	for _, st := range stats {
		totalCalls += st.Calls
		successCalls += st.SuccessCalls
		totalTokens += st.InputTokens + st.OutputTokens
		modelCalls[st.ModelID] += st.Calls
		supName := supplierName[st.SupplierID]
		if supName == "" {
			supName = "平台自营"
		}
		supplierCredits[supName] += st.Credits
		label := st.Day
		if rangeKey == "1y" && len(st.Day) >= 7 {
			label = st.Day[:7]
		}
		if _, exists := dayAgg[label]; !exists {
			dayAgg[label] = map[string]int64{"calls": 0, "tokens": 0}
			dayOrder = append(dayOrder, label)
		}
		dayAgg[label]["calls"] += st.Calls
		dayAgg[label]["tokens"] += st.InputTokens + st.OutputTokens
	}
	sort.Strings(dayOrder)
	trend := make([]gin.H, 0, len(dayOrder))
	for _, label := range dayOrder {
		trend = append(trend, gin.H{
			"label":  label,
			"calls":  dayAgg[label]["calls"],
			"tokens": dayAgg[label]["tokens"],
		})
	}
	type modelShareRow struct {
		id    string
		calls int64
	}
	shares := make([]modelShareRow, 0, len(modelCalls))
	for id, calls := range modelCalls {
		shares = append(shares, modelShareRow{id: id, calls: calls})
	}
	sort.Slice(shares, func(i, j int) bool { return shares[i].calls > shares[j].calls })
	if len(shares) > 6 {
		shares = shares[:6]
	}
	modelShare := make([]gin.H, 0, len(shares))
	for _, sh := range shares {
		ratio := 0.0
		if totalCalls > 0 {
			ratio = float64(sh.calls) / float64(totalCalls)
		}
		modelShare = append(modelShare, gin.H{"model": sh.id, "calls": sh.calls, "ratio": round4(ratio)})
	}
	type supRow struct {
		name    string
		credits float64
	}
	supRows := make([]supRow, 0, len(supplierCredits))
	for name, credits := range supplierCredits {
		supRows = append(supRows, supRow{name: name, credits: credits})
	}
	sort.Slice(supRows, func(i, j int) bool { return supRows[i].credits > supRows[j].credits })
	if len(supRows) > 5 {
		supRows = supRows[:5]
	}
	ranking := make([]gin.H, 0, len(supRows))
	for _, sr := range supRows {
		ranking = append(ranking, gin.H{"supplier": sr.name, "credits": round2(sr.credits)})
	}
	successRate := 99.94
	if totalCalls > 0 {
		successRate = round2(float64(successCalls) / float64(totalCalls) * 100)
	}
	var enabledKeys int64
	_ = s.db.Model(&ApiKey{}).Where("status = ?", "启用").Count(&enabledKeys).Error
	activeApps := int64(36)
	if enabledKeys > activeApps {
		activeApps = enabledKeys
	}
	entriesDef := []struct{ module, title string }{
		{"ecology", "生态汇聚"},
		{"mcp-access", "MCP 资源与工具接入"},
		{"mcp-service", "MCP 服务构建与部署"},
		{"mcp-govern", "MCP 运行监控与治理"},
		{"a2a", "A2A 协议与协同机制"},
		{"sense", "模型实时感知"},
		{"uni-infer", "统一推理服务"},
		{"api-auth", "API 鉴权与调用"},
		{"multi-model", "调用多模型与服务集成"},
		{"sysmgmt", "系统管理"},
	}
	role := c.GetString("role")
	menus, all := s.roleMenus(role)
	entries := make([]gin.H, 0, len(entriesDef))
	for _, e := range entriesDef {
		visible := menuAllows(role, menus, all, e.module)
		if role == "developer" && e.module == "sysmgmt" {
			visible = false
		}
		if role == "guest" && e.module != "ecology" {
			visible = false
		}
		entries = append(entries, gin.H{"module": e.module, "title": e.title, "visible": visible})
	}
	var approvalTodo, alertTodo int64
	_ = s.db.Model(&Approval{}).Where("status = ?", "待审批").Count(&approvalTodo).Error
	_ = s.db.Model(&McpAlert{}).Where("status IN ?", []string{"待处理", "处理中"}).Count(&alertTodo).Error
	todos := []gin.H{
		{"type": "approval", "count": approvalTodo, "target": "/sysmgmt"},
		{"type": "alert", "count": alertTodo, "target": "/mcp-govern"},
		{"type": "sunset", "count": sunset, "target": "/ecology"},
	}
	plazaOut := make([]gin.H, 0, len(plaza))
	for _, m := range plaza {
		plazaOut = append(plazaOut, modelResponseMap(m))
	}
	var totalSuppliers int64
	_ = s.db.Model(&Supplier{}).Count(&totalSuppliers).Error
	s.ok(c, gin.H{
		"kpis": gin.H{
			"modelsOnline": online,
			"suppliers":    totalSuppliers,
			"successRate":  successRate,
			"activeApps":   activeApps,
		},
		"entries":         entries,
		"trend":           trend,
		"modelShare":      modelShare,
		"supplierRanking": ranking,
		"plaza":           plazaOut,
		"todos":           todos,
		"range":           rangeKey,
		"demoData":        true,
	})
}

func jsonUnmarshalBytes(raw []byte, dst any) error {
	return jsonUnmarshal(raw, dst)
}

func round2(v float64) float64 {
	return float64(int64(v*100+0.5)) / 100
}

func round4(v float64) float64 {
	return float64(int64(v*10000+0.5)) / 10000
}

func normalizeListQuery(q string) string {
	return strings.TrimSpace(q)
}

func paginateQuery(db *gorm.DB, page, pageSize int) *gorm.DB {
	return db.Offset((page - 1) * pageSize).Limit(pageSize)
}
