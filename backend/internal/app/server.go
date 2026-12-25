package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type Server struct {
	cfg       Config
	db        *gorm.DB
	ai        *AIClient
	limiter   *RateLimiter
	healthMu  sync.Mutex
	healthAt  time.Time
	healthVal aiHealthSnapshot
}

type aiHealthSnapshot struct {
	configured bool
	model      string
	status     string
	err        error
}

func NewServer(cfg Config, db *gorm.DB) *Server {
	return &Server{
		cfg:     cfg,
		db:      db,
		ai:      newAIClient(cfg),
		limiter: NewRateLimiter(),
	}
}

func Run(args []string) error {
	cfg := loadConfig()
	seedOnly := strings.TrimSpace(os.Getenv("MOMA_SEED_ONLY")) == "1"
	for _, a := range args {
		if a == "--seed-only" {
			seedOnly = true
		}
	}
	db, err := openDB(cfg)
	if err != nil {
		return err
	}
	if err := migrate(db); err != nil {
		return fmt.Errorf("数据库迁移失败: %w", err)
	}
	if err := seedAll(db, cfg.SeedDir); err != nil {
		return fmt.Errorf("种子导入失败: %w", err)
	}
	if seedOnly {
		return nil
	}
	gin.SetMode(gin.ReleaseMode)
	srv := NewServer(cfg, db)
	engine := srv.Router()
	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           engine,
		ReadHeaderTimeout: 10 * time.Second,
	}
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() {
		log.Printf("moma backend listening on %s (driver=%s)", cfg.Addr, cfg.DBDriver)
		errCh <- httpSrv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = httpSrv.Shutdown(shutdownCtx)
		return nil
	case serveErr := <-errCh:
		if errors.Is(serveErr, http.ErrServerClosed) {
			return nil
		}
		return serveErr
	}
}

func (s *Server) Router() *gin.Engine {
	r := gin.New()
	r.Use(s.serverMiddleware())
	r.Use(s.recoveryMiddleware())
	r.Use(s.corsMiddleware())
	r.Use(s.requestIDMiddleware())
	r.Use(s.roleMiddleware())
	r.Use(s.accessLogMiddleware())
	r.Use(s.rbacMiddleware())

	v1 := r.Group("/moma/api/v1")
	{
		v1.GET("/health", s.handleHealth)
		v1.GET("/meta", s.handleMeta)
		v1.GET("/home/summary", s.handleHomeSummary)

		v1.GET("/models", s.handleListModels)
		v1.POST("/models", s.handleCreateModel)
		v1.POST("/models/validate", s.handleValidateModel)
		v1.GET("/models/:id", s.handleGetModel)
		v1.PATCH("/models/:id", s.handlePatchModel)
		v1.POST("/models/:id/evaluate", s.handleEvaluateModel)
		v1.POST("/models/:id/admit", s.handleAdmitModel)
		v1.PATCH("/models/:id/status", s.handleModelStatus)
		v1.GET("/models/:id/versions", s.handleModelVersions)
		v1.POST("/models/:id/versions", s.handleCreateModelVersion)
		v1.POST("/models/:id/trial", s.handleModelTrial)
		v1.POST("/models/:id/probe", s.handleModelProbe)

		v1.GET("/suppliers", s.handleListSuppliers)
		v1.POST("/suppliers", s.handleCreateSupplier)
		v1.POST("/suppliers/batch", s.handleBatchSuppliers)
		v1.GET("/suppliers/:id", s.handleGetSupplier)
		v1.PATCH("/suppliers/:id", s.handlePatchSupplier)
		v1.POST("/suppliers/:id/probe", s.handleProbeSupplier)

		v1.GET("/api-keys", s.handleListAPIKeys)
		v1.POST("/api-keys", s.handleCreateAPIKey)
		v1.GET("/api-keys/:id", s.handleGetAPIKey)
		v1.PATCH("/api-keys/:id", s.handlePatchAPIKey)
		v1.POST("/api-keys/:id/disable", s.handleDisableAPIKey)
		v1.POST("/api-keys/:id/enable", s.handleEnableAPIKey)
		v1.POST("/api-keys/:id/rotate", s.handleRotateAPIKey)

		v1.GET("/routing/preferences", s.handleGetRoutingPreferences)
		v1.PUT("/routing/preferences", s.handlePutRoutingPreferences)
		v1.POST("/routing/preview", s.handleRoutePreview)

		v1.GET("/intents", s.handleListIntents)
		v1.POST("/intents", s.handleCreateIntent)
		v1.PATCH("/intents/:code", s.handlePatchIntent)
		v1.POST("/intents/:code/toggle", s.handleToggleIntent)

		v1.GET("/usage/stats", s.handleUsageStats)
		v1.GET("/usage/export", s.handleUsageExport)

		v1.GET("/mcp/tools", s.handleListMcpTools)
		v1.POST("/mcp/tools", s.handleCreateMcpTool)
		v1.GET("/mcp/tools/:id", s.handleGetMcpTool)
		v1.PATCH("/mcp/tools/:id", s.handlePatchMcpTool)
		v1.POST("/mcp/tools/:id/refresh", s.handleRefreshMcpTool)
		v1.POST("/mcp/tools/:id/toggle", s.handleToggleMcpTool)
		v1.GET("/mcp/resources", s.handleListMcpResources)
		v1.POST("/mcp/resources", s.handleCreateMcpResource)
		v1.GET("/mcp/templates", s.handleListMcpTemplates)
		v1.POST("/mcp/templates", s.handleCreateMcpTemplate)
		v1.PATCH("/mcp/templates/:id", s.handlePatchMcpTemplate)
		v1.POST("/mcp/templates/:id/rollback", s.handleRollbackMcpTemplate)
		v1.GET("/mcp/services", s.handleListMcpServices)
		v1.POST("/mcp/services/:id/scale", s.handleScaleMcpService)
		v1.POST("/mcp/services/:id/upgrade", s.handleUpgradeMcpService)
		v1.POST("/mcp/services/:id/rollback", s.handleRollbackMcpService)
		v1.GET("/mcp/deployments", s.handleListMcpDeployments)
		v1.POST("/mcp/deployments", s.handleCreateMcpDeployment)
		v1.GET("/mcp/deployments/:id", s.handleGetMcpDeployment)
		v1.POST("/mcp/deployments/:id/cancel", s.handleCancelMcpDeployment)
		v1.GET("/mcp/alerts", s.handleListMcpAlerts)
		v1.POST("/mcp/alerts/:id/resolve", s.handleResolveMcpAlert)
		v1.GET("/mcp/credentials", s.handleListMcpCredentials)
		v1.POST("/mcp/credentials", s.handleCreateMcpCredential)
		v1.POST("/mcp/credentials/:id/rotate", s.handleRotateMcpCredential)
		v1.POST("/mcp/credentials/:id/revoke", s.handleRevokeMcpCredential)
		v1.GET("/mcp/route-policy", s.handleGetMcpRoutePolicy)
		v1.PUT("/mcp/route-policy", s.handlePutMcpRoutePolicy)
		v1.GET("/mcp/conversions", s.handleListConversions)
		v1.POST("/mcp/conversions", s.handleCreateConversion)
		v1.POST("/mcp/conversions/test", s.handleTestConversion)

		v1.GET("/a2a/agents", s.handleListA2AAgents)
		v1.POST("/a2a/agents", s.handleCreateA2AAgent)
		v1.POST("/a2a/agents/:id/refresh", s.handleRefreshA2AAgent)
		v1.GET("/a2a/tasks", s.handleListA2ATasks)
		v1.POST("/a2a/tasks", s.handleCreateA2ATask)
		v1.GET("/a2a/tasks/:id", s.handleGetA2ATask)
		v1.POST("/a2a/tasks/:id/cancel", s.handleCancelA2ATask)
		v1.POST("/a2a/interop-test", s.handleA2AInteropTest)

		v1.GET("/probes", s.handleListProbes)
		v1.GET("/probes/:id", s.handleGetProbe)
		v1.POST("/failover/simulate", s.handleFailoverSimulate)
		v1.GET("/rate-limit-policies", s.handleListRateLimitPolicies)
		v1.PUT("/rate-limit-policies/:id", s.handleUpdateRateLimitPolicy)
		v1.GET("/rate-limit-hits", s.handleListRateLimitHits)
		v1.GET("/microservices", s.handleListMicroservices)
		v1.GET("/configs", s.handleListConfigs)
		v1.PUT("/configs/:key", s.handleUpdateConfig)

		v1.POST("/infer/chat", s.handleInferChat)
		v1.GET("/infer/batch-tasks", s.handleListBatchTasks)
		v1.POST("/infer/batch-tasks", s.handleCreateBatchTask)
		v1.GET("/infer/batch-tasks/:id", s.handleGetBatchTask)
		v1.POST("/infer/batch-tasks/:id/cancel", s.handleCancelBatchTask)
		v1.POST("/api-auth/tokens", s.handleCreateToken)
		v1.GET("/api-auth/token-history", s.handleTokenHistory)
		v1.GET("/api-service/capabilities", s.handleAPIServiceCapabilities)
		v1.GET("/multi-model/overview", s.handleMultiModelOverview)
		v1.GET("/orchestrations", s.handleListOrchestrations)
		v1.POST("/orchestrations", s.handleCreateOrchestration)
		v1.GET("/orchestrations/:id", s.handleGetOrchestration)
		v1.PUT("/orchestrations/:id", s.handleSaveOrchestration)
		v1.DELETE("/orchestrations/:id", s.handleDeleteOrchestration)

		v1.GET("/sys/roles", s.handleListRoles)
		v1.GET("/sys/permissions", s.handlePermissions)
		v1.GET("/sys/orgs", s.handleListOrgs)
		v1.POST("/sys/orgs", s.handleCreateOrg)
		v1.PATCH("/sys/orgs/:id", s.handlePatchOrg)
		v1.GET("/sys/members", s.handleListMembers)
		v1.PATCH("/sys/members/:id", s.handlePatchMember)
		v1.GET("/sys/approvals", s.handleListApprovals)
		v1.POST("/sys/approvals", s.handleCreateApproval)
		v1.POST("/sys/approvals/:id/decide", s.handleDecideApproval)
		v1.GET("/sys/audit", s.handleListAudit)
		v1.GET("/sys/security/events", s.handleListSecurityEvents)

		v1.GET("/ai/runs", s.handleListAIRuns)
		v1.GET("/ai/runs/:id", s.handleGetAIRun)
	}
	r.GET("/api/v1/health", s.handleHealth)
	r.NoRoute(s.handleNoRoute)
	return r
}

func (s *Server) serverMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Set("server", s)
		c.Next()
	}
}

func (s *Server) recoveryMiddleware() gin.HandlerFunc {
	return gin.CustomRecovery(func(c *gin.Context, recovered any) {
		_ = recovered
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "服务内部错误，请稍后重试", "")
	})
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Header("Access-Control-Allow-Origin", "*")
		c.Header("Access-Control-Allow-Methods", "GET,POST,PUT,PATCH,DELETE,OPTIONS")
		c.Header("Access-Control-Allow-Headers", "Content-Type,Authorization,X-MoMA-Role,X-Request-Id,Idempotency-Key")
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) requestIDMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		rid := strings.TrimSpace(c.GetHeader("X-Request-Id"))
		if rid == "" {
			rid = newID("req")
		}
		if len(rid) > 120 {
			rid = rid[:120]
		}
		c.Set("requestId", rid)
		c.Header("X-Request-Id", rid)
		c.Next()
	}
}

func normalizeRole(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if code, ok := roleCodeByName[raw]; ok {
		return code
	}
	lower := strings.ToLower(raw)
	if code, ok := roleCodeByName[lower]; ok {
		return code
	}
	return raw
}

func (s *Server) roleMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := strings.TrimSpace(c.GetHeader("X-MoMA-Role"))
		if raw == "" {
			raw = strings.TrimSpace(c.Query("role"))
		}
		if raw == "" {
			raw = strings.TrimSpace(c.GetHeader("X-Moma-Role"))
		}
		if raw == "" {
			raw = strings.TrimSpace(os.Getenv("MOMA_ROLE"))
		}
		if raw == "" {
			raw = "platform_admin"
		}
		role := normalizeRole(raw)
		c.Set("role", role)
		c.Set("actor", actorDisplay(role))
		c.Set("actorUsername", actorUsername(role))
		c.Set("actorKey", actorKey(role))
		c.Next()
	}
}

func (s *Server) accessLogMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()
		c.Next()
		status := c.Writer.Status()
		role, _ := c.Get("role")
		rid := requestID(c)
		log.Printf("{\"requestId\":\"%s\",\"method\":\"%s\",\"path\":\"%s\",\"status\":%d,\"latencyMs\":%d,\"role\":\"%v\"}",
			rid, c.Request.Method, c.Request.URL.Path, status, elapsedMs(start), role)
	}
}

func apiPathOf(c *gin.Context) string {
	p := c.Request.URL.Path
	for _, prefix := range []string{"/moma/api/v1", "/api/v1"} {
		if strings.HasPrefix(p, prefix) {
			p = strings.TrimPrefix(p, prefix)
			break
		}
	}
	if p == "" {
		p = "/"
	}
	return p
}

func (s *Server) rbacMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		role := c.GetString("role")
		method := c.Request.Method
		if method == http.MethodOptions {
			c.Next()
			return
		}
		path := apiPathOf(c)
		if role == "platform_admin" {
			c.Next()
			return
		}
		if role != "ops" && role != "developer" && role != "guest" {
			s.denyRequest(c, "未知角色，无法访问")
			return
		}
		if role == "guest" {
			guestPublic := method == http.MethodGet && (path == "/health" || path == "/meta" || path == "/home/summary" || path == "/models" || (strings.HasPrefix(path, "/models/") && strings.Count(path, "/") == 2))
			if guestPublic {
				c.Next()
				return
			}
			s.denyRequest(c, "访客仅可浏览公开模型与平台信息")
			return
		}
		if method == http.MethodGet && isPublicPath(path) {
			c.Next()
			return
		}
		if role == "ops" {
			if method != http.MethodGet && (strings.HasPrefix(path, "/sys/orgs") || strings.HasPrefix(path, "/sys/members") || path == "/configs" || strings.HasPrefix(path, "/configs/")) {
				s.denyRequest(c, "运营人员无权调整组织、成员权限与关键配置")
				return
			}
			c.Next()
			return
		}
		// developer
		if stringSliceContains([]string{"/sys/", "/configs"}, pathPrefixMatch(path)) {
			s.denyRequest(c, "应用开发者无权访问系统管理与关键配置")
			return
		}
		if allowedDeveloper(method, path) {
			c.Next()
			return
		}
		s.denyRequest(c, "应用开发者无权执行该管理操作")
	}
}

func pathPrefixMatch(path string) string {
	if strings.HasPrefix(path, "/sys/") || path == "/sys" {
		return "/sys/"
	}
	if strings.HasPrefix(path, "/configs") {
		return "/configs"
	}
	return ""
}

func stringSliceContains(list []string, target string) bool {
	if target == "" {
		return false
	}
	for _, v := range list {
		if v == target {
			return true
		}
	}
	return false
}

func isPublicPath(path string) bool {
	if path == "/health" || path == "/meta" || path == "/home/summary" {
		return true
	}
	if path == "/models" || strings.HasPrefix(path, "/models/") {
		return true
	}
	if path == "/suppliers" || strings.HasPrefix(path, "/suppliers/") {
		return true
	}
	return false
}

func allowedDeveloper(method, path string) bool {
	if strings.HasPrefix(path, "/mcp/") || strings.HasPrefix(path, "/a2a/") ||
		strings.HasPrefix(path, "/infer/") || strings.HasPrefix(path, "/api-auth/") ||
		strings.HasPrefix(path, "/api-service/") || strings.HasPrefix(path, "/multi-model/") ||
		strings.HasPrefix(path, "/orchestrations") || strings.HasPrefix(path, "/usage/") ||
		strings.HasPrefix(path, "/api-keys") || strings.HasPrefix(path, "/ai/") {
		return true
	}
	if strings.HasPrefix(path, "/routing/preferences") {
		return method == http.MethodGet
	}
	if path == "/routing/preview" && method == http.MethodPost {
		return true
	}
	if strings.HasPrefix(path, "/models/") && method == http.MethodPost && strings.HasSuffix(path, "/trial") {
		return true
	}
	if path == "/intents" && method == http.MethodGet {
		return true
	}
	if (path == "/probes" || strings.HasPrefix(path, "/probes/")) && method == http.MethodGet {
		return true
	}
	if (path == "/rate-limit-policies" || strings.HasPrefix(path, "/rate-limit-hits") || path == "/microservices") && method == http.MethodGet {
		return true
	}
	return false
}

func (s *Server) denyRequest(c *gin.Context, message string) {
	path := apiPathOf(c)
	s.audit(c, "权限校验", c.Request.Method+" "+path, "角色越权访问被拒绝："+message, "拒绝", true)
	s.fail(c, http.StatusForbidden, "FORBIDDEN", message, "已记录安全审计，请切换具备权限的角色")
}

func (s *Server) audit(c *gin.Context, module, action, content, result string, security bool) {
	role := c.GetString("role")
	ev := AuditEvent{
		ID:         newID("audit"),
		OccurredAt: time.Now().UTC(),
		Actor:      actorDisplay(role),
		Role:       role,
		Module:     module,
		Action:     action,
		Content:    sanitizeExcerpt(content, 400),
		Result:     result,
		RequestID:  requestID(c),
		IP:         c.ClientIP(),
		Security:   security,
	}
	_ = s.db.Create(&ev).Error
}

func actorDisplay(role string) string {
	if name, ok := roleNameByCode[role]; ok {
		return name
	}
	return role
}

func actorUsername(role string) string {
	switch role {
	case "platform_admin":
		return "admin"
	case "ops":
		return "zhanggong"
	case "developer":
		return "ligong"
	case "guest":
		return "guest01"
	default:
		return "admin"
	}
}

func actorKey(role string) string {
	switch role {
	case "platform_admin", "ops":
		return "当前用户"
	case "developer":
		return "应用开发者"
	case "guest":
		return "访客"
	default:
		return "当前用户"
	}
}

func (s *Server) handleNoRoute(c *gin.Context) {
	if s.cfg.WebRoot != "" && strings.HasPrefix(c.Request.URL.Path, "/moma/") && !strings.HasPrefix(c.Request.URL.Path, "/moma/api/") {
		rel := strings.TrimPrefix(c.Request.URL.Path, "/moma/")
		if rel == "" {
			rel = "index.html"
		}
		target := s.cfg.WebRoot + "/" + rel
		if st, err := os.Stat(target); err == nil && !st.IsDir() {
			c.File(target)
			return
		}
		index := s.cfg.WebRoot + "/index.html"
		if st, err := os.Stat(index); err == nil && !st.IsDir() {
			c.File(index)
			return
		}
	}
	s.fail(c, http.StatusNotFound, "NOT_FOUND", "接口不存在", c.Request.URL.Path)
}

func newID(prefix string) string {
	return prefix + "_" + time.Now().UTC().Format("20060102150405") + "_" + randomHex(4)
}
