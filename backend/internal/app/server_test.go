package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"
)

type testEnv struct {
	t      *testing.T
	srv    *Server
	engine *gin.Engine
	db     *gorm.DB
	ai     *httptest.Server
	mode   string
}

func newTestEnv(t *testing.T, aiMode string) *testEnv {
	t.Helper()
	gin.SetMode(gin.TestMode)
	dir := t.TempDir()
	cfg := Config{
		DBDriver:     "sqlite",
		DBDSN:        "file:" + dir + "/test.db?cache=shared",
		SeedDir:      "",
		AIBaseURL:    "http://127.0.0.1:1",
		AITimeout:    2 * time.Second,
		LLMModel:     "deepseek-v4.1-flash",
		DemoMode:     true,
		SecretEncKey: "",
	}
	db, err := openDB(cfg)
	if err != nil {
		t.Fatalf("openDB: %v", err)
	}
	if err := migrate(db); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	if err := seedAll(db, ""); err != nil {
		t.Fatalf("seedAll: %v", err)
	}
	env := &testEnv{t: t, db: db, mode: aiMode}
	env.ai = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		body := map[string]any{}
		if r.Body != nil {
			_ = json.NewDecoder(r.Body).Decode(&body)
		}
		switch {
		case r.URL.Path == "/health":
			_ = json.NewEncoder(w).Encode(map[string]any{"status": "ok", "configured": env.mode != "degraded", "model": "deepseek-v4.1-flash"})
		case strings.HasSuffix(r.URL.Path, "/model-trial"):
			if env.mode == "degraded" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"reply": "", "model": "deepseek-v4.1-flash", "status": "degraded", "degraded": true,
					"degradedReason": "未配置模型密钥（MOMA_LLM_API_KEY），无法调用真实模型",
					"latencyMs":      0, "usage": map[string]any{"promptTokens": 0, "completionTokens": 0, "totalTokens": 0},
					"needsReview": true,
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"reply": "水稻追肥应结合叶色与土壤检测结果，适量追施氮肥并保持田间水分管理。",
				"model": "deepseek-v4.1-flash", "status": "ok", "degraded": false,
				"latencyMs": 25, "usage": map[string]any{"promptTokens": 12, "completionTokens": 24, "totalTokens": 36},
				"needsReview": true,
			})
		case strings.HasSuffix(r.URL.Path, "/intent-route"):
			if env.mode == "degraded" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"intent": "agri_qa", "confidence": 0.4, "l1Type": "model",
					"recommendedModel": "moma-agri-72b", "status": "degraded", "degraded": true,
					"degradedReason": "未配置模型密钥（MOMA_LLM_API_KEY），已使用规则候选兜底",
					"model":          "deepseek-v4.1-flash", "latencyMs": 1,
					"usage":       map[string]any{"promptTokens": 0, "completionTokens": 0, "totalTokens": 0},
					"needsReview": true,
				})
				return
			}
			cands := []map[string]any{}
			if arr, ok := body["ruleCandidates"].([]any); ok {
				for _, item := range arr {
					if m, ok := item.(map[string]any); ok {
						cands = append(cands, map[string]any{"modelId": m["modelId"], "score": m["score"], "reason": m["reason"]})
					}
				}
			}
			if len(cands) == 0 {
				cands = []map[string]any{{"modelId": "moma-agri-72b", "score": 92.0, "reason": "规则候选"}}
			}
			rec := cands[0]["modelId"]
			_ = json.NewEncoder(w).Encode(map[string]any{
				"intent": "agri_qa", "intentName": "农业知识问答", "confidence": 0.91, "l1Type": "model",
				"targetCapability": "模型 · 农业大模型", "backupCapability": "模型 · 作物长势分析 13B",
				"recommendedModel": rec, "candidates": cands,
				"reason": "规则候选与 AI 意图分类一致", "status": "ok", "degraded": false,
				"model": "deepseek-v4.1-flash", "latencyMs": 31,
				"usage":       map[string]any{"promptTokens": 18, "completionTokens": 20, "totalTokens": 38},
				"needsReview": true,
			})
		case strings.HasSuffix(r.URL.Path, "/model-probe"):
			if env.mode == "degraded" {
				_ = json.NewEncoder(w).Encode(map[string]any{
					"available": false, "ok": false, "status": "不可用", "source": "active",
					"model": "deepseek-v4.1-flash", "latencyMs": 0, "ttftMs": 0, "e2eMs": 0,
					"degraded": true, "degradedReason": "未配置模型密钥（MOMA_LLM_API_KEY），无法进行真实模型探测",
					"error": "未配置模型密钥（MOMA_LLM_API_KEY），无法进行真实模型探测",
					"usage": map[string]any{"promptTokens": 0, "completionTokens": 0, "totalTokens": 0},
				})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"available": true, "ok": true, "status": "正常", "source": "active",
				"model": "deepseek-v4.1-flash", "ttftMs": 12, "e2eMs": 25, "latencyMs": 25, "tps": 48.0,
				"availability": 100.0, "promptTokens": 4, "completionTokens": 2, "totalTokens": 6,
				"degraded": false, "needsReview": true,
			})
		default:
			http.NotFound(w, r)
		}
	}))
	cfg.AIBaseURL = env.ai.URL
	env.srv = NewServer(cfg, db)
	env.engine = env.srv.Router()
	t.Cleanup(func() {
		env.ai.Close()
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return env
}

func (e *testEnv) request(method, path, role string, body any) (int, map[string]any) {
	e.t.Helper()
	var reader *bytes.Reader
	if body == nil {
		reader = bytes.NewReader(nil)
	} else {
		raw, err := json.Marshal(body)
		if err != nil {
			e.t.Fatalf("marshal body: %v", err)
		}
		reader = bytes.NewReader(raw)
	}
	req := httptest.NewRequest(method, path, reader)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if role == "" {
		role = "platform_admin"
	}
	req.Header.Set("X-MoMA-Role", role)
	rec := httptest.NewRecorder()
	e.engine.ServeHTTP(rec, req)
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		e.t.Fatalf("%s %s response not JSON (status %d): %s", method, path, rec.Code, rec.Body.String())
	}
	return rec.Code, out
}

func dataOf(t *testing.T, resp map[string]any) map[string]any {
	t.Helper()
	d, ok := resp["data"].(map[string]any)
	if !ok {
		t.Fatalf("response data is not object: %#v", resp)
	}
	return d
}

func itemsOf(t *testing.T, resp map[string]any) []any {
	t.Helper()
	d := dataOf(t, resp)
	items, ok := d["items"].([]any)
	if !ok {
		t.Fatalf("data.items is not array: %#v", d)
	}
	return items
}

func requireStatus(t *testing.T, got, want int, resp map[string]any, label string) {
	t.Helper()
	if got != want {
		t.Fatalf("%s: status %d, want %d, resp=%#v", label, got, want, resp)
	}
}

func requireEnvelope(t *testing.T, resp map[string]any) {
	t.Helper()
	if resp["requestId"] == nil || resp["boundary"] == nil {
		t.Fatalf("missing envelope fields: %#v", resp)
	}
}

func TestSeedIdempotentAndCounts(t *testing.T) {
	env := newTestEnv(t, "ok")
	if err := seedAll(env.db, ""); err != nil {
		t.Fatalf("second seed: %v", err)
	}
	counts := map[string]int64{"models": 9, "suppliers": 4, "api_keys": 3, "intents": 4, "mcp_tools": 4, "a2a_agents": 5, "a2a_tasks": 4, "roles": 4}
	for table, want := range counts {
		var got int64
		if err := env.db.Table(table).Count(&got).Error; err != nil {
			t.Fatalf("count %s: %v", table, err)
		}
		if got != want {
			t.Fatalf("table %s count = %d, want %d", table, got, want)
		}
	}
	var alerts, templates, configs int64
	env.db.Table("mcp_alerts").Count(&alerts)
	env.db.Table("mcp_templates").Count(&templates)
	env.db.Table("system_configs").Count(&configs)
	if alerts < 3 || templates < 5 || configs < 9 {
		t.Fatalf("supplemental seed missing: alerts=%d templates=%d configs=%d", alerts, templates, configs)
	}
}

func TestModelCRUDStateMachineAndValidation(t *testing.T) {
	env := newTestEnv(t, "ok")
	code, resp := env.request("GET", "/moma/api/v1/models/moma-agri-72b", "", nil)
	requireStatus(t, code, 200, resp, "get seed model")
	requireEnvelope(t, resp)
	data := dataOf(t, resp)
	if data["id"] != "moma-agri-72b" || data["status"] != "公开上线" {
		t.Fatalf("unexpected model: %v", data)
	}
	dupBody := map[string]any{"id": "moma-agri-72b", "name": "重复模型", "capabilityType": "语言模型", "inputModality": "文本", "outputModality": "文本", "contextLen": "8K", "supplierId": "cmcc-self", "version": "v1.0", "endpoint": "https://api.example.com/v1/chat/completions", "billingMode": "按 Token"}
	code, resp = env.request("POST", "/moma/api/v1/models", "", dupBody)
	requireStatus(t, code, 409, resp, "duplicate model")
	if resp["error"].(map[string]any)["code"] != "CONFLICT" {
		t.Fatalf("duplicate error code: %v", resp)
	}
	badBody := map[string]any{"id": "bad-model", "name": "", "capabilityType": "语言模型", "inputModality": "文本", "outputModality": "文本", "contextLen": "8K", "supplierId": "cmcc-self", "version": "v1.0", "endpoint": "not-url", "billingMode": "未知"}
	code, resp = env.request("POST", "/moma/api/v1/models/validate", "", badBody)
	requireStatus(t, code, 200, resp, "validate invalid")
	if dataOf(t, resp)["valid"] != false {
		t.Fatalf("validate should be invalid: %v", resp)
	}
	newBody := map[string]any{"id": "test-model-1", "name": "测试模型", "capabilityType": "语言模型", "inputModality": "文本", "outputModality": "文本", "contextLen": "32K", "supplierId": "cmcc-self", "version": "v1.0", "endpoint": "https://api.example.com/v1/chat/completions", "billingMode": "按 Token", "tags": []string{"测试"}}
	code, resp = env.request("POST", "/moma/api/v1/models", "", newBody)
	requireStatus(t, code, 201, resp, "create model")
	if dataOf(t, resp)["status"] != "待校验" {
		t.Fatalf("new model status: %v", dataOf(t, resp))
	}
	code, resp = env.request("POST", "/moma/api/v1/models/test-model-1/evaluate", "", map[string]any{"techScore": 91, "effectScore": 88, "safetyScore": 95, "stabilityScore": 90, "triggerType": "manual", "reason": "复评"})
	requireStatus(t, code, 200, resp, "evaluate")
	if dataOf(t, resp)["totalScore"].(float64) != 91 {
		t.Fatalf("eval total: %v", dataOf(t, resp))
	}
	code, resp = env.request("POST", "/moma/api/v1/models/test-model-1/admit", "", map[string]any{"step": 1, "decision": "reject", "comment": ""})
	requireStatus(t, code, 422, resp, "admit reject without reason")
	code, resp = env.request("POST", "/moma/api/v1/models/test-model-1/admit", "", map[string]any{"step": 1, "decision": "approve", "comment": "通过"})
	requireStatus(t, code, 200, resp, "admit step1")
	code, resp = env.request("POST", "/moma/api/v1/models/test-model-1/admit", "", map[string]any{"step": 1, "decision": "approve", "comment": "再次"})
	requireStatus(t, code, 409, resp, "admit step already decided")
	code, resp = env.request("PATCH", "/moma/api/v1/models/test-model-1/status", "", map[string]any{"status": "公开上线", "reason": "非法跳转"})
	requireStatus(t, code, 409, resp, "illegal status jump")
	code, resp = env.request("PATCH", "/moma/api/v1/models/test-model-1/status", "", map[string]any{"status": "灰度", "reason": "灰度验证"})
	requireStatus(t, code, 200, resp, "status gray")
	code, resp = env.request("PATCH", "/moma/api/v1/models/test-model-1/status", "", map[string]any{"status": "公开上线", "reason": "验证通过"})
	requireStatus(t, code, 200, resp, "status online")
	code, resp = env.request("GET", "/moma/api/v1/models/test-model-1/versions", "", nil)
	requireStatus(t, code, 200, resp, "versions")
	if arr, ok := resp["data"].([]any); !ok || len(arr) == 0 {
		t.Fatalf("versions should be non-empty array: %v", resp)
	}
	code, resp = env.request("GET", "/moma/api/v1/models/not-exist", "", nil)
	requireStatus(t, code, 404, resp, "model 404")
	if resp["error"].(map[string]any)["code"] != "NOT_FOUND" || resp["timestamp"] == nil {
		t.Fatalf("404 error envelope: %v", resp)
	}
}

func TestKeysTokensAndRBAC(t *testing.T) {
	env := newTestEnv(t, "ok")
	keyBody := map[string]any{"name": "测试密钥", "appName": "测试应用", "scopeModels": []string{"全部公开模型"}, "scopeSuppliers": []string{"全部可信供应商"}, "limitType": "token", "limitValue": 1000000, "period": "day"}
	code, resp := env.request("POST", "/moma/api/v1/api-keys", "", keyBody)
	requireStatus(t, code, 201, resp, "create key")
	created := dataOf(t, resp)
	keyID, _ := created["id"].(string)
	signingSecret, _ := created["signingSecret"].(string)
	apiKey, _ := created["apiKey"].(string)
	if keyID == "" || signingSecret == "" || !strings.HasPrefix(apiKey, "sk-moma-") {
		t.Fatalf("created key incomplete: %v", created)
	}
	var stored ApiKey
	env.db.Where("id = ?", keyID).First(&stored)
	if stored.SecretEnc == "" || strings.Contains(stored.SecretEnc, signingSecret) || stored.KeyHash == "" || strings.Contains(stored.KeyHash, apiKey) {
		t.Fatalf("key secret stored insecurely")
	}
	code, resp = env.request("GET", "/moma/api/v1/api-keys", "", nil)
	requireStatus(t, code, 200, resp, "list keys")
	rawResp, _ := json.Marshal(resp)
	if strings.Contains(string(rawResp), signingSecret) || strings.Contains(string(rawResp), apiKey) || strings.Contains(string(rawResp), "signingSecret") {
		t.Fatalf("key list leaks secret: %s", string(rawResp))
	}
	items := itemsOf(t, resp)
	for _, it := range items {
		prefix, _ := it.(map[string]any)["keyPrefix"].(string)
		if !strings.HasPrefix(prefix, "sk-") || !strings.Contains(prefix, "*") {
			t.Fatalf("key prefix not masked: %v", it)
		}
	}
	code, resp = env.request("POST", "/moma/api/v1/api-auth/tokens", "", map[string]any{"keyId": keyID, "signingSecret": signingSecret, "ttlSec": 300})
	requireStatus(t, code, 200, resp, "create token")
	auth, _ := dataOf(t, resp)["authorization"].(string)
	if !strings.HasPrefix(auth, "Bearer "+keyID+":") {
		t.Fatalf("token format: %v", dataOf(t, resp))
	}
	code, resp = env.request("GET", "/moma/api/v1/api-auth/token-history", "", nil)
	requireStatus(t, code, 200, resp, "token history")
	histRaw, _ := json.Marshal(resp)
	if strings.Contains(string(histRaw), auth) || strings.Contains(string(histRaw), signingSecret) {
		t.Fatalf("token history leaks token")
	}
	code, resp = env.request("POST", "/moma/api/v1/api-keys/"+keyID+"/disable", "", map[string]any{})
	requireStatus(t, code, 200, resp, "disable key")
	code, resp = env.request("POST", "/moma/api/v1/api-auth/tokens", "", map[string]any{"keyId": keyID, "signingSecret": signingSecret, "ttlSec": 300})
	requireStatus(t, code, 403, resp, "token after disable")
	if resp["error"].(map[string]any)["code"] != "FORBIDDEN" {
		t.Fatalf("disabled token code: %v", resp)
	}
	code, resp = env.request("POST", "/moma/api/v1/api-keys/"+keyID+"/enable", "", map[string]any{})
	requireStatus(t, code, 409, resp, "enable disabled key")
	// RBAC
	code, resp = env.request("POST", "/moma/api/v1/sys/orgs", "guest", map[string]any{"name": "越权组织", "parentId": "org-agri", "adminUser": "x"})
	requireStatus(t, code, 403, resp, "guest create org")
	code, resp = env.request("GET", "/moma/api/v1/sys/audit?security=true", "guest", nil)
	requireStatus(t, code, 403, resp, "guest read audit")
	code, resp = env.request("GET", "/moma/api/v1/models", "guest", nil)
	requireStatus(t, code, 200, resp, "guest models")
	code, resp = env.request("POST", "/moma/api/v1/models", "developer", map[string]any{"id": "dev-model", "name": "dev"})
	requireStatus(t, code, 403, resp, "developer create model")
	code, resp = env.request("GET", "/moma/api/v1/ai/runs?kind=model_trial", "", nil)
	requireStatus(t, code, 200, resp, "ai runs")
	code, resp = env.request("GET", "/moma/api/v1/sys/security/events", "", nil)
	requireStatus(t, code, 200, resp, "security events")
	if len(itemsOf(t, resp)) == 0 {
		t.Fatalf("security events should contain RBAC denials")
	}
}

func TestRoutingPreviewTrialProbeAndDegrade(t *testing.T) {
	env := newTestEnv(t, "ok")
	code, resp := env.request("POST", "/moma/api/v1/routing/preview", "", map[string]any{"input": "水稻叶片出现黄斑，如何判断病害并施肥？"})
	requireStatus(t, code, 200, resp, "route preview")
	d := dataOf(t, resp)
	if d["status"] != "ok" || d["degraded"] != false || d["needsReview"] != true || d["recommendedModel"] == "" || d["l1Type"] == "" || d["aiRunId"] == "" {
		t.Fatalf("route preview result: %v", d)
	}
	if arr, ok := d["ruleCandidates"].([]any); !ok || len(arr) == 0 {
		t.Fatalf("rule candidates missing: %v", d)
	}
	code, resp = env.request("POST", "/moma/api/v1/models/moma-agri-72b/trial", "", map[string]any{"messages": []map[string]string{{"role": "user", "content": "请说明水稻追肥要点"}}, "temperature": 0.2, "maxTokens": 128})
	requireStatus(t, code, 200, resp, "trial ok")
	td := dataOf(t, resp)
	if td["status"] != "ok" || td["degraded"] != false || td["needsReview"] != true || td["reply"] == "" || td["aiRunId"] == "" || td["latencyMs"].(float64) <= 0 || td["usage"].(map[string]any)["totalTokens"].(float64) <= 0 {
		t.Fatalf("trial result: %v", td)
	}
	code, resp = env.request("POST", "/moma/api/v1/models/moma-agri-72b/probe", "", map[string]any{"messages": []map[string]string{{"role": "user", "content": "ping"}}, "maxTokens": 16})
	requireStatus(t, code, 200, resp, "probe ok")
	pd := dataOf(t, resp)
	if pd["available"] != true || pd["status"] != "正常" || pd["source"] != "active" || pd["degraded"] != false || pd["totalTokens"].(float64) <= 0 || pd["aiRunId"] == "" {
		t.Fatalf("probe result: %v", pd)
	}
	code, resp = env.request("GET", "/moma/api/v1/ai/runs?kind=intent_route", "", nil)
	requireStatus(t, code, 200, resp, "ai runs intent")
	if len(itemsOf(t, resp)) == 0 {
		t.Fatalf("intent ai run missing")
	}
	code, resp = env.request("GET", "/moma/api/v1/ai/runs?kind=model_probe", "", nil)
	requireStatus(t, code, 200, resp, "ai runs probe")
	if len(itemsOf(t, resp)) == 0 {
		t.Fatalf("probe ai run missing")
	}

	degradedEnv := newTestEnv(t, "degraded")
	code, resp = degradedEnv.request("POST", "/moma/api/v1/models/moma-agri-72b/trial", "", map[string]any{"messages": []map[string]string{{"role": "user", "content": "无 Key 降级测试"}}, "maxTokens": 64})
	requireStatus(t, code, 200, resp, "trial degraded")
	dd := dataOf(t, resp)
	if dd["degraded"] != true || dd["status"] != "degraded" || dd["reply"] != "" || dd["needsReview"] != true || !strings.Contains(dd["degradedReason"].(string), "MOMA_LLM_API_KEY") {
		t.Fatalf("degraded result: %v", dd)
	}
	code, resp = degradedEnv.request("POST", "/moma/api/v1/routing/preview", "", map[string]any{"input": "土壤墒情数据分析"})
	requireStatus(t, code, 200, resp, "preview degraded")
	rd := dataOf(t, resp)
	if rd["degraded"] != true || rd["status"] != "degraded" || len(rd["ruleCandidates"].([]any)) == 0 || rd["recommendedModel"] == "" {
		t.Fatalf("degraded preview should keep rule candidates: %v", rd)
	}
}

func TestRateLimiter(t *testing.T) {
	l := NewRateLimiter()
	rpm, tpm := 2, 100
	now := time.Now()
	if d := l.Check("k", &rpm, &tpm, 10, now); !d.Allowed {
		t.Fatalf("first request rejected")
	}
	if d := l.Check("k", &rpm, &tpm, 10, now); !d.Allowed {
		t.Fatalf("second request rejected")
	}
	if d := l.Check("k", &rpm, &tpm, 10, now); d.Allowed || d.Dimension != "RPM" {
		t.Fatalf("third should be RPM limited: %+v", d)
	}
	l2 := NewRateLimiter()
	tpm2 := 10
	if d := l2.Check("k", nil, &tpm2, 11, now); d.Allowed || d.Dimension != "TPM" {
		t.Fatalf("TPM limit should trigger: %+v", d)
	}
}

func TestMcpA2ABatchOrchestration(t *testing.T) {
	env := newTestEnv(t, "ok")
	code, resp := env.request("POST", "/moma/api/v1/mcp/tools", "", map[string]any{"name": "测试工具", "url": "mcp://test.example/sse", "authType": "请求头 Token", "token": "placeholder-token"})
	requireStatus(t, code, 201, resp, "create mcp tool")
	toolID, _ := dataOf(t, resp)["id"].(string)
	if strings.Contains(fmt.Sprint(resp), "placeholder-token") {
		t.Fatalf("tool token leaked in response")
	}
	code, resp = env.request("POST", "/moma/api/v1/mcp/tools/"+toolID+"/refresh", "", map[string]any{})
	requireStatus(t, code, 200, resp, "refresh tool")
	code, resp = env.request("POST", "/moma/api/v1/mcp/tools/"+toolID+"/toggle", "", map[string]any{})
	requireStatus(t, code, 200, resp, "toggle tool")
	code, resp = env.request("GET", "/moma/api/v1/mcp/tools/mcp-tool-01", "developer", nil)
	requireStatus(t, code, 403, resp, "non-creator tool get")
	code, resp = env.request("POST", "/moma/api/v1/mcp/templates", "", map[string]any{"name": "测试模板", "scenario": "种植监测", "kind": "custom", "description": "测试"})
	requireStatus(t, code, 201, resp, "create template")
	code, resp = env.request("POST", "/moma/api/v1/mcp/deployments", "", map[string]any{"name": "测试部署", "mode": "batch", "order": "concurrent", "templateId": "tpl-rice-seedling", "serviceIds": []string{}})
	requireStatus(t, code, 201, resp, "create deployment")
	code, resp = env.request("POST", "/moma/api/v1/mcp/deployments", "", map[string]any{"name": "无效部署", "mode": "batch", "order": "concurrent", "templateId": "not-exist"})
	requireStatus(t, code, 422, resp, "deployment resource validation")
	code, resp = env.request("GET", "/moma/api/v1/mcp/alerts", "", nil)
	requireStatus(t, code, 200, resp, "alerts")
	alert := itemsOf(t, resp)[0].(map[string]any)
	code, resp = env.request("POST", "/moma/api/v1/mcp/alerts/"+alert["id"].(string)+"/resolve", "", map[string]any{"resolution": "已恢复"})
	requireStatus(t, code, 200, resp, "resolve alert")
	code, resp = env.request("POST", "/moma/api/v1/mcp/credentials", "", map[string]any{"agentName": "测试智能体", "readScope": []string{"数据"}, "executeScope": []string{"执行"}})
	requireStatus(t, code, 201, resp, "create credential")
	credID, _ := dataOf(t, resp)["id"].(string)
	code, resp = env.request("POST", "/moma/api/v1/mcp/credentials/"+credID+"/rotate", "", map[string]any{})
	requireStatus(t, code, 200, resp, "rotate credential")
	code, resp = env.request("POST", "/moma/api/v1/mcp/credentials/"+credID+"/revoke", "", map[string]any{})
	requireStatus(t, code, 200, resp, "revoke credential")
	code, resp = env.request("PUT", "/moma/api/v1/mcp/route-policy", "", map[string]any{"strategy": "weighted", "cacheEnabled": true, "cacheTtlSec": 0, "nodes": []map[string]any{{"id": "n1"}}})
	requireStatus(t, code, 422, resp, "route policy cache ttl validation")
	code, resp = env.request("POST", "/moma/api/v1/mcp/conversions/test", "", map[string]any{"sourceFormat": "XML", "targetFormat": "CSV", "sample": "<features><plot>A-12</plot><pest>aphid</pest></features>"})
	requireStatus(t, code, 200, resp, "conversion test")
	if dataOf(t, resp)["fieldIntegrity"] != true || dataOf(t, resp)["converted"] == "" {
		t.Fatalf("conversion result: %v", dataOf(t, resp))
	}
	// A2A
	code, resp = env.request("POST", "/moma/api/v1/a2a/agents", "", map[string]any{"name": "测试智能体", "url": "https://agri.example.com/a2a/test"})
	requireStatus(t, code, 201, resp, "a2a agent create")
	code, resp = env.request("POST", "/moma/api/v1/a2a/agents", "", map[string]any{"name": "坏地址", "url": "not-a-url"})
	requireStatus(t, code, 422, resp, "a2a bad url")
	code, resp = env.request("POST", "/moma/api/v1/a2a/tasks", "", map[string]any{"toAgent": "植保决策智能体", "messageType": "结构化数据", "content": "生成施药方案"})
	requireStatus(t, code, 201, resp, "a2a task create")
	taskID, _ := dataOf(t, resp)["id"].(string)
	code, resp = env.request("POST", "/moma/api/v1/a2a/tasks/"+taskID+"/cancel", "", map[string]any{})
	requireStatus(t, code, 200, resp, "a2a task cancel")
	code, resp = env.request("POST", "/moma/api/v1/a2a/tasks/"+taskID+"/cancel", "", map[string]any{})
	requireStatus(t, code, 409, resp, "a2a task cancel twice")
	code, resp = env.request("POST", "/moma/api/v1/a2a/interop-test", "", map[string]any{"scenario": "A2A 任务调用 MCP 工具"})
	requireStatus(t, code, 200, resp, "interop test")
	if dataOf(t, resp)["demoData"] != true {
		t.Fatalf("interop demo boundary missing")
	}
	// Batch
	code, resp = env.request("POST", "/moma/api/v1/infer/batch-tasks", "", map[string]any{"name": "超限", "modelId": "agri-crop-13b", "fileName": "a.jsonl", "fileSize": 1024, "fileLines": 50001})
	requireStatus(t, code, 422, resp, "batch lines limit")
	code, resp = env.request("POST", "/moma/api/v1/infer/batch-tasks", "", map[string]any{"name": "超大", "modelId": "agri-crop-13b", "fileName": "a.jsonl", "fileSize": 110000000, "fileLines": 10})
	requireStatus(t, code, 413, resp, "batch size limit")
	code, resp = env.request("POST", "/moma/api/v1/infer/batch-tasks", "", map[string]any{"name": "合法", "modelId": "agri-crop-13b", "fileName": "a.jsonl", "fileSize": 100, "fileLines": 1, "content": "{\"messages\":[{\"role\":\"user\",\"content\":\"hi\"}]}\n"})
	requireStatus(t, code, 201, resp, "batch create")
	batchID, _ := dataOf(t, resp)["id"].(string)
	code, resp = env.request("POST", "/moma/api/v1/infer/batch-tasks/"+batchID+"/cancel", "", map[string]any{})
	requireStatus(t, code, 200, resp, "batch cancel")
	// Orchestration
	validOrch := map[string]any{"name": "测试编排", "nodes": []map[string]any{{"id": "n1", "type": "http_entry", "name": "入口"}, {"id": "n2", "type": "model", "name": "模型"}}, "edges": []map[string]any{{"from": "n1", "to": "n2"}}}
	code, resp = env.request("POST", "/moma/api/v1/orchestrations", "", validOrch)
	requireStatus(t, code, 201, resp, "orchestration create")
	orchID, _ := dataOf(t, resp)["id"].(string)
	cycle := map[string]any{"name": "环路编排", "nodes": []map[string]any{{"id": "n1", "type": "http_entry", "name": "入口"}, {"id": "n2", "type": "model", "name": "模型"}}, "edges": []map[string]any{{"from": "n1", "to": "n2"}, {"from": "n2", "to": "n1"}}}
	code, resp = env.request("PUT", "/moma/api/v1/orchestrations/"+orchID, "", cycle)
	requireStatus(t, code, 422, resp, "orchestration cycle")
	orphan := map[string]any{"name": "孤立编排", "nodes": []map[string]any{{"id": "n1", "type": "http_entry", "name": "入口"}, {"id": "n2", "type": "model", "name": "孤立"}}, "edges": []map[string]any{}}
	code, resp = env.request("PUT", "/moma/api/v1/orchestrations/"+orchID, "", orphan)
	requireStatus(t, code, 422, resp, "orchestration orphan")
	code, resp = env.request("PUT", "/moma/api/v1/orchestrations/"+orchID, "", validOrch)
	requireStatus(t, code, 200, resp, "orchestration save")
}

func TestSystemApprovalAndPersistence(t *testing.T) {
	env := newTestEnv(t, "ok")
	code, resp := env.request("POST", "/moma/api/v1/sys/orgs", "", map[string]any{"name": "测试组织", "parentId": "org-agri", "type": "子企业", "adminUser": "测试管理员", "quotaModels": 2, "quotaTokens": 1000000})
	requireStatus(t, code, 201, resp, "create org")
	code, resp = env.request("GET", "/moma/api/v1/sys/members", "", nil)
	requireStatus(t, code, 200, resp, "members")
	member := itemsOf(t, resp)[0].(map[string]any)
	code, resp = env.request("PATCH", "/moma/api/v1/sys/members/"+member["id"].(string), "", map[string]any{"role": "应用开发者", "usageLevel": "L3", "modelScope": []string{"moma-agri-72b"}, "status": "启用"})
	requireStatus(t, code, 200, resp, "patch member")
	code, resp = env.request("POST", "/moma/api/v1/sys/approvals", "", map[string]any{"orgId": "org-pilot-a", "scope": "测试申请", "reason": "测试用途", "expectedAt": "2026-12-26"})
	requireStatus(t, code, 201, resp, "create approval")
	apprID, _ := dataOf(t, resp)["id"].(string)
	code, resp = env.request("POST", "/moma/api/v1/sys/approvals/"+apprID+"/decide", "", map[string]any{"decision": "reject", "comment": ""})
	requireStatus(t, code, 422, resp, "reject without reason")
	code, resp = env.request("POST", "/moma/api/v1/sys/approvals/"+apprID+"/decide", "", map[string]any{"decision": "reject", "comment": "用途不足"})
	requireStatus(t, code, 200, resp, "reject approval")
	code, resp = env.request("POST", "/moma/api/v1/sys/approvals/"+apprID+"/decide", "", map[string]any{"decision": "approve", "comment": "改判"})
	requireStatus(t, code, 409, resp, "approval immutable")
	code, resp = env.request("GET", "/moma/api/v1/sys/audit?module=系统", "", nil)
	requireStatus(t, code, 200, resp, "audit")
	if len(itemsOf(t, resp)) == 0 {
		t.Fatalf("audit logs empty")
	}
	// Restart-style persistence: new server on same database.
	cfg := env.srv.cfg
	srv2 := NewServer(cfg, env.db)
	engine2 := srv2.Router()
	req := httptest.NewRequest("GET", "/moma/api/v1/sys/orgs", nil)
	req.Header.Set("X-MoMA-Role", "platform_admin")
	rec := httptest.NewRecorder()
	engine2.ServeHTTP(rec, req)
	if rec.Code != 200 || !strings.Contains(rec.Body.String(), "测试组织") {
		t.Fatalf("created org not persisted: %d %s", rec.Code, rec.Body.String())
	}
}

func TestSecurityIsolationAndTokenNonce(t *testing.T) {
	env := newTestEnv(t, "ok")
	// Token signatures must differ for same key/TTL/replay protection.
	keyBody := map[string]any{"name": "安全测试密钥", "appName": "安全测试应用", "scopeModels": []string{"全部公开模型"}, "scopeSuppliers": []string{"全部可信供应商"}, "limitType": "token", "limitValue": 1000000, "period": "day"}
	code, resp := env.request("POST", "/moma/api/v1/api-keys", "", keyBody)
	requireStatus(t, code, 201, resp, "create security key")
	created := dataOf(t, resp)
	keyID, _ := created["id"].(string)
	secret, _ := created["signingSecret"].(string)
	code, r1 := env.request("POST", "/moma/api/v1/api-auth/tokens", "", map[string]any{"keyId": keyID, "signingSecret": secret, "ttlSec": 300})
	requireStatus(t, code, 200, r1, "token 1")
	code, r2 := env.request("POST", "/moma/api/v1/api-auth/tokens", "", map[string]any{"keyId": keyID, "signingSecret": secret, "ttlSec": 300})
	requireStatus(t, code, 200, r2, "token 2")
	a1, _ := dataOf(t, r1)["authorization"].(string)
	a2, _ := dataOf(t, r2)["authorization"].(string)
	if a1 == "" || a1 == a2 {
		t.Fatalf("tokens must use unique nonce/signature: %q vs %q", a1, a2)
	}
	// Developer cannot see/disable seed keys or other token history.
	code, resp = env.request("GET", "/moma/api/v1/api-keys", "developer", nil)
	requireStatus(t, code, 200, resp, "developer key list")
	raw, _ := json.Marshal(resp)
	if strings.Contains(string(raw), "ak-prod-01") {
		t.Fatalf("developer can see other keys: %s", raw)
	}
	code, resp = env.request("POST", "/moma/api/v1/api-keys/ak-prod-01/disable", "developer", map[string]any{})
	requireStatus(t, code, 403, resp, "developer disable other key")
	code, resp = env.request("GET", "/moma/api/v1/api-auth/token-history?keyId=ak-prod-01", "developer", nil)
	requireStatus(t, code, 403, resp, "developer token history other key")
	code, resp = env.request("GET", "/moma/api/v1/usage/stats?range=7d", "developer", nil)
	requireStatus(t, code, 200, resp, "developer usage")
	if calls, _ := dataOf(t, resp)["calls"].(float64); calls != 0 {
		t.Fatalf("developer should not see platform-wide usage, got calls=%v", calls)
	}
	// Guest public boundary.
	code, resp = env.request("GET", "/moma/api/v1/suppliers", "guest", nil)
	requireStatus(t, code, 403, resp, "guest suppliers")
	code, resp = env.request("GET", "/moma/api/v1/models/agri-video-gen/versions", "guest", nil)
	requireStatus(t, code, 403, resp, "guest gray versions")
	// Ops cannot edit critical configs.
	code, resp = env.request("PUT", "/moma/api/v1/configs/probe_frequency_public_sec", "ops", map[string]any{"value": 10, "reason": "test"})
	requireStatus(t, code, 403, resp, "ops config put")
	// Infer requires Authorization.
	code, resp = env.request("POST", "/moma/api/v1/infer/chat", "", map[string]any{"model": "moma-agri-72b", "messages": []any{map[string]any{"role": "user", "content": "hi"}}})
	requireStatus(t, code, 401, resp, "infer without auth")
	// Developer cannot operate platform MCP services/templates.
	code, resp = env.request("POST", "/moma/api/v1/mcp/services/svc-miaoqing/scale", "developer", map[string]any{"type": "horizontal", "instances": 10})
	requireStatus(t, code, 403, resp, "developer scale platform service")
	code, resp = env.request("POST", "/moma/api/v1/mcp/templates", "developer", map[string]any{"name": "越权 preset", "scenario": "种植监测", "kind": "preset", "description": "x"})
	requireStatus(t, code, 403, resp, "developer create preset")
	// Developer-created MCP tool must be owned by the creator even if client sends another owner.
	code, resp = env.request("POST", "/moma/api/v1/mcp/tools", "developer", map[string]any{"name": "开发者归属工具", "url": "mcp://dev.example/sse", "authType": "无认证", "owner": "当前用户"})
	requireStatus(t, code, 201, resp, "developer create tool")
	toolID, _ := dataOf(t, resp)["id"].(string)
	if owner, _ := dataOf(t, resp)["owner"].(string); owner != "应用开发者" {
		t.Fatalf("developer tool owner was not forced to creator: %q", owner)
	}
	code, resp = env.request("GET", "/moma/api/v1/mcp/tools?pageSize=100", "developer", nil)
	requireStatus(t, code, 200, resp, "developer tool list")
	if !strings.Contains(fmt.Sprint(resp), toolID) {
		t.Fatalf("developer cannot see own tool after create: %v", resp)
	}
}
