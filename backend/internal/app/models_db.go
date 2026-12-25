package app

import (
	"database/sql/driver"
	"fmt"
	"strconv"
	"time"

	"gorm.io/datatypes"
)

type Model struct {
	ID             string         `gorm:"primaryKey" json:"id"`
	Name           string         `json:"name"`
	Vendor         string         `json:"vendor"`
	SupplierID     string         `gorm:"index" json:"supplierId"`
	CapabilityType string         `json:"capabilityType"`
	InputModality  string         `json:"inputModality"`
	OutputModality string         `json:"outputModality"`
	Modality       string         `json:"modality"`
	ContextLen     string         `json:"contextLen"`
	Version        string         `json:"version"`
	Endpoint       string         `json:"endpoint"`
	BillingMode    string         `json:"billingMode"`
	Price          string         `json:"price"`
	Status         string         `gorm:"index" json:"status"`
	Tags           datatypes.JSON `json:"tags"`
	ZDR            bool           `json:"zdr"`
	TTFTMs         int            `json:"ttftMs"`
	TPS            float64        `json:"tps"`
	Uptime         float64        `json:"uptime"`
	Score          int            `json:"score"`
	Grade          string         `json:"grade"`
	Description    string         `json:"description"`
	Pinned         bool           `json:"pinned"`
	DemoData       bool           `json:"demoData"`
	StatusReason   string         `json:"statusReason"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt,omitempty"`
}

func (Model) TableName() string { return "models" }

type ModelVersion struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	ModelID   string    `gorm:"index" json:"modelId"`
	Version   string    `json:"version"`
	Notes     string    `json:"notes"`
	Status    string    `json:"status"`
	CreatedAt time.Time `json:"createdAt"`
}

type ModelEvaluation struct {
	ID             string    `gorm:"primaryKey" json:"id"`
	ModelID        string    `gorm:"index" json:"modelId"`
	TechScore      int       `json:"techScore"`
	EffectScore    int       `json:"effectScore"`
	SafetyScore    int       `json:"safetyScore"`
	StabilityScore int       `json:"stabilityScore"`
	TotalScore     int       `json:"totalScore"`
	Grade          string    `json:"grade"`
	Conclusion     string    `json:"conclusion"`
	TriggerType    string    `json:"triggerType"`
	Reason         string    `json:"reason"`
	Evaluator      string    `json:"evaluator"`
	DownReview     bool      `gorm:"-" json:"downReview"`
	CreatedAt      time.Time `json:"createdAt"`
}

type AdmissionFlow struct {
	ID          string    `gorm:"primaryKey" json:"id"`
	ModelID     string    `gorm:"index" json:"modelId"`
	CurrentStep int       `json:"currentStep"`
	Status      string    `json:"status"`
	Applicant   string    `json:"applicant"`
	CreatedAt   time.Time `json:"createdAt"`
	UpdatedAt   time.Time `json:"updatedAt"`
}

type AdmissionStep struct {
	ID             string     `gorm:"primaryKey" json:"id"`
	FlowID         string     `gorm:"index" json:"flowId"`
	StepNo         int        `json:"stepNo"`
	Name           string     `json:"name"`
	Status         string     `json:"status"`
	Assignee       string     `json:"assignee"`
	Comment        string     `json:"comment"`
	AttachmentName string     `json:"attachmentName"`
	DecidedAt      *time.Time `json:"decidedAt"`
}

type Supplier struct {
	ID               string    `gorm:"primaryKey" json:"id"`
	Name             string    `json:"name"`
	Contact          string    `json:"contact"`
	ProtocolTemplate string    `json:"protocolTemplate"`
	Policy           string    `json:"policy"`
	ZDR              string    `json:"zdr"`
	Status           string    `gorm:"index" json:"status"`
	Endpoint         string    `json:"endpoint"`
	AuthMasked       string    `json:"authMasked"`
	AuthEnc          string    `json:"-"`
	Models           int       `json:"models"`
	TTFTMs           int       `json:"ttftMs"`
	Uptime           float64   `json:"uptime"`
	PriceStrategy    string    `json:"priceStrategy"`
	DemoData         bool      `json:"demoData"`
	CreatedAt        time.Time `json:"createdAt"`
	UpdatedAt        time.Time `json:"updatedAt,omitempty"`
}

func (Supplier) TableName() string { return "suppliers" }

type SupplierBatch struct {
	ID         string         `gorm:"primaryKey" json:"id"`
	SupplierID string         `gorm:"index" json:"supplierId"`
	Status     string         `json:"status"`
	Results    datatypes.JSON `json:"results"`
	CreatedAt  time.Time      `json:"createdAt"`
}

type ApiKey struct {
	ID             string         `gorm:"primaryKey" json:"id"`
	Name           string         `json:"name"`
	AppName        string         `json:"appName"`
	KeyPrefix      string         `json:"keyPrefix"`
	KeyHash        string         `json:"-"`
	SecretEnc      string         `json:"-"`
	ScopeModels    datatypes.JSON `json:"scopeModels"`
	ScopeSuppliers datatypes.JSON `json:"scopeSuppliers"`
	LimitType      string         `json:"limitType"`
	LimitValue     int64          `json:"limitValue"`
	Period         string         `json:"period"`
	Status         string         `gorm:"index" json:"status"`
	ExpiresAt      *time.Time     `json:"expiresAt"`
	LastCalledAt   *time.Time     `json:"lastCalledAt"`
	OwnerUser      string         `json:"owner"`
	DisabledAt     *time.Time     `json:"disabledAt,omitempty"`
	DemoData       bool           `json:"demoData"`
	CreatedAt      time.Time      `json:"createdAt"`
	UpdatedAt      time.Time      `json:"updatedAt,omitempty"`
}

func (ApiKey) TableName() string { return "api_keys" }

type KeyTokenHistory struct {
	ID         string    `gorm:"primaryKey" json:"id"`
	KeyID      string    `gorm:"index" json:"keyId"`
	TTLSec     int       `json:"ttlSec"`
	ExpiresAt  time.Time `json:"expiresAt"`
	Result     string    `json:"result"`
	FailReason string    `json:"failReason"`
	CreatedAt  time.Time `json:"createdAt"`
}

type RoutePreference struct {
	ID                    string         `gorm:"primaryKey" json:"id"`
	Name                  string         `json:"name"`
	IsDefault             bool           `json:"isDefault"`
	DefaultModel          string         `json:"defaultModel"`
	FallbackModel         string         `json:"fallbackModel"`
	Strategy              string         `json:"strategy"`
	ProviderSort          string         `json:"providerSort"`
	ParamOverrideDisabled bool           `json:"paramOverrideDisabled"`
	CacheEnabled          bool           `json:"cacheEnabled"`
	ZDROnly               bool           `json:"zdrOnly"`
	DistillOnly           bool           `json:"distillOnly"`
	ContentSafety         bool           `json:"contentSafety"`
	WhitelistMode         string         `json:"whitelistMode"`
	Whitelist             datatypes.JSON `json:"whitelist"`
	Blacklist             datatypes.JSON `json:"blacklist"`
	UpdatedBy             string         `json:"updatedBy"`
	CreatedAt             time.Time      `json:"createdAt,omitempty"`
	UpdatedAt             time.Time      `json:"updatedAt,omitempty"`
}

func (RoutePreference) TableName() string { return "route_preferences" }

type Intent struct {
	Code             string    `gorm:"primaryKey" json:"code"`
	Name             string    `json:"name"`
	Description      string    `json:"description"`
	TargetCapability string    `json:"targetCapability"`
	BackupCapability string    `json:"backupCapability"`
	Enabled          bool      `json:"enabled"`
	CreatedAt        time.Time `json:"createdAt,omitempty"`
	UpdatedAt        time.Time `json:"updatedAt,omitempty"`
}

func (Intent) TableName() string { return "intents" }

type UsageStat struct {
	ID           string  `gorm:"primaryKey" json:"id"`
	Day          string  `gorm:"index" json:"day"`
	ModelID      string  `gorm:"index" json:"modelId"`
	SupplierID   string  `json:"supplierId"`
	Calls        int64   `json:"calls"`
	SuccessCalls int64   `json:"successCalls"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	Credits      float64 `json:"credits"`
	Images       int64   `json:"images"`
	Videos       int64   `json:"videos"`
	DemoData     bool    `json:"demoData"`
}

func (UsageStat) TableName() string { return "usage_stats" }

type CallLog struct {
	ID          string    `gorm:"primaryKey" json:"id"`
	OccurredAt  time.Time `gorm:"index" json:"occurredAt"`
	KeyID       string    `json:"keyId"`
	ModelID     string    `json:"modelId"`
	TTFTMs      int       `json:"ttftMs"`
	TPS         float64   `json:"tps"`
	TotalTokens int64     `json:"totalTokens"`
	Credits     float64   `json:"credits"`
	Status      string    `json:"status"`
}

func (CallLog) TableName() string { return "call_logs" }

type McpTool struct {
	ID              string         `gorm:"primaryKey" json:"id"`
	Name            string         `json:"name"`
	URL             string         `json:"url"`
	AuthType        string         `json:"authType"`
	AuthSecretEnc   string         `json:"-"`
	OwnerUser       string         `gorm:"index" json:"owner"`
	Skills          datatypes.JSON `json:"skills"`
	Status          string         `gorm:"index" json:"status"`
	Calls           int64          `json:"calls"`
	LastError       string         `json:"lastError"`
	LastHandshakeAt *time.Time     `json:"lastHandshakeAt"`
	HandshakeNote   string         `json:"handshakeNote,omitempty"`
	DemoData        bool           `json:"demoData"`
	CreatedAt       time.Time      `json:"createdAt"`
	UpdatedAt       time.Time      `json:"updatedAt,omitempty"`
}

func (McpTool) TableName() string { return "mcp_tools" }

type McpResource struct {
	ID         string         `gorm:"primaryKey" json:"id"`
	Name       string         `json:"name"`
	Kind       string         `json:"kind"`
	Protocol   string         `json:"protocol"`
	Address    string         `json:"address"`
	Version    string         `json:"version"`
	Capability datatypes.JSON `json:"capability"`
	Status     string         `json:"status"`
	OwnerUser  string         `gorm:"index" json:"owner"`
	CreatedAt  time.Time      `json:"createdAt"`
}

func (McpResource) TableName() string { return "mcp_resources" }

type McpTemplate struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	Name         string         `json:"name"`
	Scenario     string         `gorm:"index" json:"scenario"`
	Kind         string         `json:"kind"`
	Version      string         `json:"version"`
	Description  string         `json:"description"`
	Config       datatypes.JSON `json:"config"`
	Status       string         `json:"status"`
	VisibleScope string         `json:"visibleScope,omitempty"`
	OwnerUser    string         `json:"owner"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt,omitempty"`
}

func (McpTemplate) TableName() string { return "mcp_templates" }

type McpTemplateVersion struct {
	ID          string         `gorm:"primaryKey" json:"id"`
	TemplateID  string         `gorm:"index" json:"templateId"`
	Version     string         `json:"version"`
	Description string         `json:"description"`
	Config      datatypes.JSON `json:"config"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
}

func (McpTemplateVersion) TableName() string { return "mcp_template_versions" }

type McpServer struct {
	ID          string         `gorm:"primaryKey" json:"id"`
	TemplateID  string         `json:"templateId"`
	OwnerUser   string         `gorm:"index" json:"owner"`
	Name        string         `json:"name"`
	Version     string         `json:"version"`
	PrevVersion string         `json:"prevVersion"`
	Instances   int            `json:"instances"`
	Spec        datatypes.JSON `json:"spec"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt,omitempty"`
}

func (McpServer) TableName() string { return "mcp_servers" }

type McpDeployment struct {
	ID         string         `gorm:"primaryKey" json:"id"`
	ServiceID  string         `json:"serviceId"`
	OwnerUser  string         `gorm:"index" json:"owner"`
	Name       string         `json:"name"`
	Mode       string         `json:"mode"`
	Order      string         `json:"order"`
	Init       string         `json:"init"`
	InitConfig datatypes.JSON `json:"initConfig,omitempty"`
	TemplateID string         `json:"templateId,omitempty"`
	ServiceIDs datatypes.JSON `json:"serviceIds,omitempty"`
	Status     string         `gorm:"index" json:"status"`
	Progress   int            `json:"progress"`
	Report     datatypes.JSON `json:"report"`
	CreatedAt  time.Time      `json:"createdAt"`
	FinishedAt *time.Time     `json:"finishedAt"`
}

func (McpDeployment) TableName() string { return "mcp_deployments" }

type McpAlert struct {
	ID             string         `gorm:"primaryKey" json:"id"`
	Level          string         `json:"level"`
	OwnerUser      string         `gorm:"index" json:"owner"`
	Type           string         `json:"type"`
	Target         string         `json:"target"`
	Threshold      string         `json:"threshold"`
	Actual         string         `json:"actual"`
	Status         string         `gorm:"index" json:"status"`
	NotifyChannels datatypes.JSON `json:"notifyChannels"`
	Handler        string         `json:"handler"`
	Resolution     string         `json:"resolution"`
	CreatedAt      time.Time      `json:"createdAt"`
	HandledAt      *time.Time     `json:"handledAt"`
}

func (McpAlert) TableName() string { return "mcp_alerts" }

type McpCredential struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	AgentName    string         `json:"agentName"`
	OwnerUser    string         `gorm:"index" json:"owner"`
	CredPrefix   string         `json:"credPrefix"`
	CredHash     string         `json:"-"`
	ReadScope    datatypes.JSON `json:"readScope"`
	ExecuteScope datatypes.JSON `json:"executeScope"`
	Status       string         `gorm:"index" json:"status"`
	RotatedAt    string         `json:"rotatedAt"`
	CreatedAt    time.Time      `json:"createdAt"`
}

func (McpCredential) TableName() string { return "mcp_credentials" }

type McpRoutePolicy struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	Strategy     string         `json:"strategy"`
	CacheEnabled bool           `json:"cacheEnabled"`
	CacheTtlSec  int            `json:"cacheTtlSec"`
	Nodes        datatypes.JSON `json:"nodes"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

func (McpRoutePolicy) TableName() string { return "mcp_route_policies" }

type ConversionRule struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	Name         string         `json:"name"`
	SourceFormat string         `json:"sourceFormat"`
	TargetFormat string         `json:"targetFormat"`
	Scenario     string         `json:"scenario"`
	Mode         string         `json:"mode"`
	Status       string         `json:"status"`
	Version      string         `json:"version"`
	Config       datatypes.JSON `json:"config"`
	CreatedAt    time.Time      `json:"createdAt,omitempty"`
	UpdatedAt    time.Time      `json:"updatedAt,omitempty"`
}

func (ConversionRule) TableName() string { return "conversion_rules" }

type A2AAgent struct {
	ID               string         `gorm:"primaryKey" json:"id"`
	Name             string         `json:"name"`
	URL              string         `json:"url"`
	Version          string         `json:"version"`
	Skills           datatypes.JSON `json:"skills"`
	MessageTypes     datatypes.JSON `json:"messageTypes"`
	Capability       datatypes.JSON `json:"capability"`
	Status           string         `gorm:"index" json:"status"`
	AuthMasked       string         `json:"authMasked,omitempty"`
	AuthEnc          string         `json:"-"`
	LastDiscoveredAt *time.Time     `json:"lastDiscoveredAt"`
	DemoData         bool           `json:"demoData"`
	CreatedAt        time.Time      `json:"createdAt"`
	UpdatedAt        time.Time      `json:"updatedAt,omitempty"`
}

func (A2AAgent) TableName() string { return "a2a_agents" }

type A2ATask struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	FromAgent    string         `json:"fromAgent"`
	ToAgent      string         `json:"toAgent"`
	MessageType  string         `json:"messageType"`
	Content      string         `json:"content"`
	Status       string         `gorm:"index" json:"status"`
	InputTokens  int64          `json:"inputTokens"`
	OutputTokens int64          `json:"outputTokens"`
	TotalTokens  int64          `json:"totalTokens"`
	Error        string         `json:"error"`
	Timeline     datatypes.JSON `json:"timeline,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	UpdatedAt    time.Time      `json:"updatedAt"`
}

func (A2ATask) TableName() string { return "a2a_tasks" }

type Probe struct {
	ID               string         `gorm:"primaryKey" json:"id"`
	ModelID          string         `gorm:"index" json:"modelId"`
	Dimension        datatypes.JSON `json:"dimension,omitempty"`
	FrequencySec     int            `json:"frequencySec,omitempty"`
	Window           string         `json:"window"`
	TTFTMs           int            `json:"ttftMs"`
	E2EMs            int            `json:"e2eMs"`
	TPS              float64        `json:"tps"`
	Availability     float64        `json:"availability"`
	Source           string         `json:"source"`
	Status           string         `json:"status"`
	Error            string         `json:"error"`
	ModelReturned    string         `json:"modelReturned,omitempty"`
	PromptTokens     int            `json:"promptTokens,omitempty"`
	CompletionTokens int            `json:"completionTokens,omitempty"`
	TotalTokens      int            `json:"totalTokens,omitempty"`
	ProbedAt         time.Time      `json:"probedAt"`
	CreatedAt        time.Time      `json:"createdAt,omitempty"`
}

func (Probe) TableName() string { return "probes" }

type AIRun struct {
	ID               string         `gorm:"primaryKey" json:"id"`
	Kind             string         `gorm:"index" json:"kind"`
	RequestID        string         `json:"requestId"`
	ModelRequested   string         `json:"modelRequested"`
	ModelReturned    string         `json:"modelReturned"`
	InputExcerpt     string         `json:"inputExcerpt"`
	OutputExcerpt    string         `json:"outputExcerpt"`
	Intent           *string        `json:"intent"`
	Confidence       *float64       `json:"confidence"`
	L1Type           *string        `json:"l1Type"`
	RecommendedModel *string        `json:"recommendedModel"`
	Candidates       datatypes.JSON `json:"candidates"`
	Reason           *string        `json:"reason"`
	LatencyMs        int            `json:"latencyMs"`
	PromptTokens     int            `json:"promptTokens"`
	CompletionTokens int            `json:"completionTokens"`
	TotalTokens      int            `json:"totalTokens"`
	Status           string         `json:"status"`
	Degraded         bool           `json:"degraded"`
	DegradedReason   string         `json:"degradedReason"`
	NeedsReview      bool           `json:"needsReview"`
	Boundary         datatypes.JSON `json:"boundary"`
	ActorRole        string         `json:"actorRole"`
	CreatedAt        time.Time      `json:"createdAt"`
}

func (AIRun) TableName() string { return "ai_runs" }

type BatchTask struct {
	ID           string         `gorm:"primaryKey" json:"id"`
	Name         string         `json:"name"`
	ModelID      string         `json:"modelId"`
	FileName     string         `json:"fileName"`
	FileSize     int64          `json:"fileSize"`
	FileLines    int            `json:"fileLines"`
	Status       string         `gorm:"index" json:"status"`
	Progress     int            `json:"progress"`
	SuccessCount int            `json:"successCount"`
	FailedCount  int            `json:"failedCount"`
	ErrorFile    string         `json:"errorFile"`
	Results      datatypes.JSON `json:"results,omitempty"`
	CreatedAt    time.Time      `json:"createdAt"`
	FinishedAt   *time.Time     `json:"finishedAt"`
}

func (BatchTask) TableName() string { return "batch_tasks" }

type Orchestration struct {
	ID        string         `gorm:"primaryKey" json:"id"`
	Name      string         `json:"name"`
	Nodes     datatypes.JSON `json:"nodes"`
	Edges     datatypes.JSON `json:"edges"`
	Status    string         `json:"status"`
	UpdatedBy string         `json:"updatedBy"`
	CreatedAt time.Time      `json:"createdAt,omitempty"`
	UpdatedAt time.Time      `json:"updatedAt,omitempty"`
}

func (Orchestration) TableName() string { return "orchestrations" }

type Org struct {
	ID               string    `gorm:"primaryKey" json:"id"`
	ParentID         *string   `gorm:"index" json:"parentId"`
	Name             string    `json:"name"`
	Type             string    `json:"type"`
	AdminUser        string    `json:"adminUser"`
	Members          int       `json:"members"`
	AuthorizedModels int       `json:"authorizedModels"`
	QuotaModels      int       `json:"quotaModels"`
	QuotaTokens      int64     `json:"quotaTokens"`
	Level            string    `json:"level"`
	CreatedAt        time.Time `json:"createdAt,omitempty"`
	UpdatedAt        time.Time `json:"updatedAt,omitempty"`
}

func (Org) TableName() string { return "orgs" }

type Member struct {
	ID          string         `gorm:"primaryKey" json:"id"`
	Username    string         `gorm:"uniqueIndex;size:128" json:"username"`
	DisplayName string         `json:"displayName"`
	OrgID       string         `gorm:"index" json:"orgId"`
	Role        string         `json:"role"`
	UsageLevel  string         `json:"usageLevel"`
	ModelScope  datatypes.JSON `json:"modelScope"`
	Status      string         `json:"status"`
	CreatedAt   time.Time      `json:"createdAt,omitempty"`
	UpdatedAt   time.Time      `json:"updatedAt,omitempty"`
}

func (Member) TableName() string { return "users" }

type Role struct {
	Code        string         `gorm:"primaryKey" json:"code"`
	Name        string         `json:"name"`
	Level       int            `json:"level"`
	Description string         `json:"description"`
	Menus       datatypes.JSON `json:"menus"`
	CreatedAt   time.Time      `json:"createdAt,omitempty"`
}

func (Role) TableName() string { return "roles" }

type RolePermission struct {
	ID         uint   `gorm:"primaryKey" json:"-"`
	RoleCode   string `gorm:"uniqueIndex:idx_role_cap;size:64" json:"roleCode"`
	Capability string `gorm:"uniqueIndex:idx_role_cap;size:128" json:"capability"`
	Permission string `json:"permission"`
	Sort       int    `json:"sort"`
}

func (RolePermission) TableName() string { return "role_permissions" }

type Approval struct {
	ID         string     `gorm:"primaryKey" json:"id"`
	Applicant  string     `json:"applicant"`
	OrgID      string     `json:"orgId"`
	Scope      string     `json:"scope"`
	Reason     string     `json:"reason"`
	ExpectedAt string     `json:"expectedAt,omitempty"`
	Status     string     `gorm:"index" json:"status"`
	Reviewer   string     `json:"reviewer"`
	Comment    string     `json:"comment"`
	CreatedAt  time.Time  `json:"createdAt"`
	DecidedAt  *time.Time `json:"decidedAt"`
}

func (Approval) TableName() string { return "approvals" }

type RateLimitPolicy struct {
	ID        string    `gorm:"primaryKey" json:"id"`
	Level     string    `gorm:"index" json:"level"`
	Name      string    `json:"name"`
	RPM       *int      `json:"rpm"`
	TPM       *int      `json:"tpm"`
	AppliesTo string    `json:"appliesTo"`
	IsSpecial bool      `json:"isSpecial"`
	Target    string    `json:"target"`
	Enabled   bool      `json:"enabled"`
	Note      string    `json:"note,omitempty"`
	Sort      int       `json:"-"`
	CreatedAt time.Time `json:"createdAt,omitempty"`
	UpdatedAt time.Time `json:"updatedAt,omitempty"`
}

func (RateLimitPolicy) TableName() string { return "rate_limit_policies" }

type RateLimitHit struct {
	ID            string    `gorm:"primaryKey" json:"id"`
	OccurredAt    time.Time `gorm:"index" json:"occurredAt"`
	Target        string    `json:"target"`
	Dimension     string    `json:"dimension"`
	Current       int       `json:"current"`
	Limit         int       `json:"limit"`
	RetryAfterSec int       `json:"retryAfterSec"`
}

func (RateLimitHit) TableName() string { return "rate_limit_hits" }

type ConfigValue []byte

func (c *ConfigValue) Scan(value any) error {
	if value == nil {
		*c = nil
		return nil
	}
	switch v := value.(type) {
	case []byte:
		*c = append((*c)[:0], v...)
	case string:
		*c = ConfigValue(v)
	case int64:
		*c = ConfigValue(strconv.FormatInt(v, 10))
	case float64:
		*c = ConfigValue(strconv.FormatFloat(v, 'f', -1, 64))
	case bool:
		if v {
			*c = ConfigValue("true")
		} else {
			*c = ConfigValue("false")
		}
	default:
		*c = ConfigValue(fmt.Sprint(v))
	}
	return nil
}

func (c ConfigValue) Value() (driver.Value, error) {
	if c == nil {
		return nil, nil
	}
	return string(c), nil
}

func (c ConfigValue) MarshalJSON() ([]byte, error) {
	if len(c) == 0 {
		return []byte("null"), nil
	}
	return []byte(c), nil
}

type SystemConfig struct {
	Key          string      `gorm:"primaryKey" json:"key"`
	Value        ConfigValue `json:"value"`
	Category     string      `json:"category"`
	Description  string      `json:"description"`
	ChangePolicy string      `json:"changePolicy"`
	UpdatedBy    string      `json:"updatedBy"`
	Sort         int         `json:"-"`
	CreatedAt    time.Time   `json:"createdAt,omitempty"`
	UpdatedAt    time.Time   `json:"updatedAt"`
}

func (SystemConfig) TableName() string { return "system_configs" }

type AuditEvent struct {
	ID         string    `gorm:"primaryKey" json:"id"`
	OccurredAt time.Time `gorm:"index" json:"occurredAt"`
	Actor      string    `json:"actor"`
	Role       string    `json:"role"`
	Module     string    `json:"module"`
	Action     string    `json:"action"`
	Content    string    `json:"content"`
	Result     string    `json:"result"`
	RequestID  string    `json:"requestId"`
	IP         string    `json:"ip"`
	Security   bool      `gorm:"index" json:"security"`
}

func (AuditEvent) TableName() string { return "audit_events" }

type Microservice struct {
	ID      string `gorm:"primaryKey" json:"-"`
	Plane   string `json:"plane"`
	Service string `json:"service"`
	Duty    string `json:"duty"`
	Sort    int    `json:"-"`
}

func (Microservice) TableName() string { return "microservices" }

func allModels() []any {
	return []any{
		&Model{}, &ModelVersion{}, &ModelEvaluation{}, &AdmissionFlow{}, &AdmissionStep{},
		&Supplier{}, &SupplierBatch{}, &ApiKey{}, &KeyTokenHistory{}, &RoutePreference{}, &Intent{},
		&UsageStat{}, &CallLog{}, &McpTool{}, &McpResource{}, &McpTemplate{}, &McpTemplateVersion{},
		&McpServer{}, &McpDeployment{}, &McpAlert{}, &McpCredential{}, &McpRoutePolicy{},
		&ConversionRule{}, &A2AAgent{}, &A2ATask{}, &Probe{}, &AIRun{}, &BatchTask{},
		&Orchestration{}, &Org{}, &Member{}, &Role{}, &RolePermission{}, &Approval{},
		&RateLimitPolicy{}, &RateLimitHit{}, &SystemConfig{}, &AuditEvent{}, &Microservice{},
	}
}
