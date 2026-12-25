package app

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/datatypes"
)

type FieldError struct {
	Field   string `json:"field"`
	Message string `json:"message"`
}

type Boundary struct {
	Label       string `json:"label"`
	DemoData    bool   `json:"demoData"`
	RealModel   bool   `json:"realModel"`
	NeedsReview bool   `json:"needsReview"`
	Model       string `json:"model,omitempty"`
	Note        string `json:"note,omitempty"`
}

const boundaryLabel = "演示数据 · 2026-12 · 真实模型推理 · 需人工复核"

func (s *Server) boundary() Boundary {
	return Boundary{
		Label:       boundaryLabel,
		DemoData:    true,
		RealModel:   true,
		NeedsReview: true,
		Model:       s.cfg.LLMModel,
		Note:        "规则层确定性执行；AI 仅作语义补充且结果需人工复核，不自动写入配置",
	}
}

func requestID(c *gin.Context) string {
	if v, ok := c.Get("requestId"); ok {
		if s, ok := v.(string); ok && s != "" {
			return s
		}
	}
	return "req_unknown"
}

func (s *Server) ok(c *gin.Context, data any) {
	c.JSON(http.StatusOK, gin.H{
		"requestId": requestID(c),
		"boundary":  s.boundary(),
		"data":      data,
	})
}

func (s *Server) created(c *gin.Context, data any) {
	c.JSON(http.StatusCreated, gin.H{
		"requestId": requestID(c),
		"boundary":  s.boundary(),
		"data":      data,
	})
}

type errorPayload struct {
	Code    string       `json:"code"`
	Message string       `json:"message"`
	Details string       `json:"details"`
	Fields  []FieldError `json:"fields"`
}

func (s *Server) fail(c *gin.Context, status int, code, message, details string, fields ...FieldError) {
	if fields == nil {
		fields = []FieldError{}
	}
	c.JSON(status, gin.H{
		"error": errorPayload{
			Code:    code,
			Message: message,
			Details: details,
			Fields:  fields,
		},
		"requestId": requestID(c),
		"timestamp": time.Now().UTC().Format(time.RFC3339),
	})
	c.Abort()
}

func (s *Server) failFields(c *gin.Context, status int, code, message string, fields []FieldError) {
	s.fail(c, status, code, message, "", fields...)
}

func (s *Server) bad(c *gin.Context, message string, fields ...FieldError) {
	s.fail(c, http.StatusUnprocessableEntity, "VALIDATION_FAILED", message, "", fields...)
}

func (s *Server) notFound(c *gin.Context, message string) {
	s.fail(c, http.StatusNotFound, "NOT_FOUND", message, "")
}

func (s *Server) conflict(c *gin.Context, message string) {
	s.fail(c, http.StatusConflict, "CONFLICT", message, "")
}

func (s *Server) forbidden(c *gin.Context, message string) {
	s.fail(c, http.StatusForbidden, "FORBIDDEN", message, "")
}

func decodeBody(c *gin.Context, dst any) error {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 8<<20))
	if err != nil {
		return err
	}
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return nil
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		return err
	}
	return nil
}

func decodeRequired(c *gin.Context, dst any) bool {
	raw, err := io.ReadAll(io.LimitReader(c.Request.Body, 8<<20))
	if err != nil {
		apiErr(c, err)
		return false
	}
	if len(strings.TrimSpace(string(raw))) == 0 {
		c.Set("bindError", "请求体不能为空")
		return false
	}
	if err := json.Unmarshal(raw, dst); err != nil {
		c.Set("bindError", "请求体不是合法 JSON")
		return false
	}
	return true
}

func bindFail(c *gin.Context) {
	msg := "请求体格式错误"
	if v, ok := c.Get("bindError"); ok {
		if s, ok := v.(string); ok && s != "" {
			msg = s
		}
	}
	s := getServer(c)
	if s != nil {
		s.bad(c, msg)
	} else {
		c.JSON(http.StatusUnprocessableEntity, gin.H{
			"error":     errorPayload{Code: "VALIDATION_FAILED", Message: msg, Fields: []FieldError{}},
			"requestId": requestID(c),
			"timestamp": time.Now().UTC().Format(time.RFC3339),
		})
		c.Abort()
	}
}

func apiErr(c *gin.Context, err error) {
	s := getServer(c)
	if s != nil {
		s.fail(c, http.StatusInternalServerError, "INTERNAL", "服务内部错误", sanitizeExcerpt(err.Error(), 300))
	} else {
		c.JSON(http.StatusInternalServerError, gin.H{"error": errorPayload{Code: "INTERNAL", Message: "服务内部错误", Fields: []FieldError{}}})
		c.Abort()
	}
}

func getServer(c *gin.Context) *Server {
	if v, ok := c.Get("server"); ok {
		if s, ok := v.(*Server); ok {
			return s
		}
	}
	return nil
}

func pageParams(c *gin.Context) (page, pageSize, offset int) {
	page = 1
	pageSize = 20
	if raw := c.Query("page"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			page = n
		}
	}
	if raw := c.Query("pageSize"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			pageSize = n
		}
	} else if raw := c.Query("page_size"); raw != "" {
		if n, err := strconv.Atoi(raw); err == nil && n > 0 {
			pageSize = n
		}
	}
	if pageSize > 100 {
		pageSize = 100
	}
	offset = (page - 1) * pageSize
	return
}

func paginated(items any, total int64, page, pageSize int) gin.H {
	return gin.H{
		"items":    items,
		"total":    total,
		"page":     page,
		"pageSize": pageSize,
	}
}

func rawJSON(v any) datatypes.JSON {
	b, err := json.Marshal(v)
	if err != nil {
		return datatypes.JSON([]byte("null"))
	}
	return datatypes.JSON(b)
}

func jsonStrings(raw datatypes.JSON) []string {
	var out []string
	if len(raw) == 0 {
		return []string{}
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		return []string{}
	}
	if out == nil {
		return []string{}
	}
	return out
}

func mustJSONMap(raw datatypes.JSON) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func parseTimeFlexible(raw string) *time.Time {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	layouts := []string{
		time.RFC3339Nano, time.RFC3339, "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02",
	}
	for _, layout := range layouts {
		if t, err := time.Parse(layout, raw); err == nil {
			return &t
		}
	}
	return nil
}

func parseDateFlexible(raw string) *time.Time {
	return parseTimeFlexible(raw)
}

func parseBoolQuery(raw string) (bool, bool) {
	if raw == "" {
		return false, false
	}
	b, err := strconv.ParseBool(raw)
	if err != nil {
		return false, false
	}
	return b, true
}

func trim(s string) string { return strings.TrimSpace(s) }

func validURL(raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return false
	}
	lower := strings.ToLower(raw)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") || strings.HasPrefix(lower, "mcp://")
}

func ensureArrayJSON(raw datatypes.JSON) datatypes.JSON {
	if len(raw) == 0 || string(raw) == "null" {
		return datatypes.JSON([]byte("[]"))
	}
	return raw
}

func statusOrError(c *gin.Context, err error) {
	if errors.Is(err, errNotFound) {
		s := getServer(c)
		s.notFound(c, "资源不存在")
		return
	}
	apiErr(c, err)
}

var errNotFound = fmt.Errorf("not found")
