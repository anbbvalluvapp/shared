package coremodel

import (
	"database/sql/driver"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"time"
	"valluvapp/shared"
)

const SCHEMA_NAME = "core"

const MODULE_NAME = SCHEMA_NAME + shared.MODEL_SUFFIX

// Tenant is a standalone table which provides the necessary
// parent for all records
// Every other record in the datamodel is tenanted

type JSON map[string]any

func (d JSON) Value() (driver.Value, error) {
	return json.Marshal(d)
}

func (d *JSON) Scan(value interface{}) error {
	if value == nil {
		return nil
	} else {
		switch v := value.(type) {
		case string:
			return json.Unmarshal([]byte(v), d)
		case []byte:
			return json.Unmarshal(v, d)
		default:
			return fmt.Errorf("JSONB value of unknown type %T", value)
		}
	}
}

type Tenant struct {
	shared.DeletableEntity
	shared.Effective
	_ shared.EntityComment `comment:"A Tenant is an organization or an entity that is hosted on this platform"`

	shared.HasUnique      `unique:"Mnemonic"`
	shared.HasDisplaySpec `fields:"Mnemonic,Name" format:"%s %s"`

	Mnemonic  string  `attr:"mnemonic,size:16" comment:"The mnemonic for the tenant. An alphanumeric value of size 16"`
	Name      string  `attr:"name,size:128" comment:"The legal name of the tenant."`
	BrandName string  `attr:"brand_name,size:32,nullable" comment:"Brand name, if there is one. Not mandatory"`
	Meta      JSON    `attr:"meta" comment:"A json of meta data about the tenant"`
	Config    JSON    `attr:"config" comment:"A json of the configuration for the tenant"`
	Users     []*User `rel:"has_many,nullable" comment:"Users that are attached to this tenant"`
}

var TENANT_TYPE = reflect.TypeFor[Tenant]()

var (
	TenantKey = shared.TypedContextKey[Tenant]{Name: "tenant"}
	UserKey   = shared.TypedContextKey[User]{Name: "user"}
)

type WithTenant struct {
	Tenant *Tenant `rel:"belongs_to"`
}

type Tenanted interface {
	IsTenanted() bool
}

type Entity struct {
	shared.Entity
	WithTenant
}

func (Entity) IsTenanted() bool {
	return true
}

type UpdatableEntity struct {
	shared.UpdatableEntity
	WithTenant
}

type DeletableEntity struct {
	shared.DeletableEntity
	WithTenant
}

type EntityWithEffective struct {
	Entity
	shared.Effective
}

type UpdatableEntityWithEffective struct {
	UpdatableEntity
	shared.Effective
}

type DeletableEntityWithEffective struct {
	DeletableEntity
	shared.Effective
}

type Attachment struct {
	DeletableEntity
	shared.PolymorphicLink
	shared.HasDisplaySpec `fields:"Name,Size" format:"%s (%d bytes)"`
	_                     shared.EntityComment `comment:"An attachment descriptor. Lightweight pointer with metadata about an attached file."`

	Name     string         `attr:"name,notnull,size:128" comment:"Name of the file in this attachment"`
	MimeType string         `attr:"mime_type,size:64,notnull" comment:"The Mime Type of the file in this attachment"`
	Size     int64          `attr:"size,notnull" comment:"The size of the file in bytes"`
	KindA    string         `attr:"kind_a,nullable,size:32" comment:"Kind of the attachment (e.g. id_card, claim_doc, labreport, log, screenshot)"`
	KindB    string         `attr:"kind_b,nullable,size:32"`
	KindC    string         `attr:"kind_c,nullable,size:32"`
	Meta     map[string]any `attr:"meta,nullable" comment:"A JSON that is meta information about the attachment."`
}

type AttachmentContent struct {
	Entity
	shared.HasUnique `unique:"AttachmentId"`
	_                shared.EntityComment `comment:"Stores the binary file contents for an attachment in a strict 1-to-1 relationship"`

	Attachment *Attachment `rel:"belongs_to,notnull" comment:"Parent attachment descriptor"`
	Contents   shared.Blob `attr:"contents,notnull" json:"-" comment:"The raw binary BLOB payload"`
}

type ManyToMany struct {
	DeletableEntity `schema:"core"`
	_               shared.EntityComment `comment:"A ManyToMany is a bridge table that links two entities together in a many-to-many relationship"`
}

var MANY_TO_MANY_TYPE = reflect.TypeFor[ManyToMany]()

type WithAttachments struct {
	Attachments []*Attachment `rel:"linked_to,nullable"`
}

const (
	GroupStrategySelfAssign = "SELF_ASSIGN"
	GroupStrategyRandom     = "RANDOM"

	UserRoleUser    = "USER"
	UserRoleManager = "MANAGER"
	UserRoleAdmin   = "ADMIN"

	SexMale   = "M"
	SexFemale = "F"
	SexThird  = "T"

	ScopeModeAny   = "ANY"
	ScopeModeOps   = "OPS"
	ScopeModeParty = "PARTY"
)

// Person provides standardized demographic attributes (all nullable by default).
// Embedding entities can override nullability or column widths per field via shared.HasOverrides.
type Person struct {
	FirstName   string    `attr:"first_name,size:64,nullable" comment:"Given name of the person"`
	LastName    string    `attr:"last_name,size:64,nullable" comment:"Family name or surname of the person"`
	DateOfBirth time.Time `attr:"dob,nullable" olap:"age_base" comment:"Date of birth"`
	Sex         string    `attr:"sex,size:1,nullable" olap:"dim" comment:"Biological or legal sex classification: M (Male), F (Female), T (Third)"`
}

// Address is a polymorphic, effective-dated physical/postal address linked to any domain party or user.
type Address struct {
	DeletableEntityWithEffective
	shared.PolymorphicLink
	shared.HasDisplaySpec `fields:"AddressType,City,State,Country" format:"[%s] %s, %s %s"`
	_                     shared.EntityComment `comment:"Polymorphic effective-dated physical/postal address linked to any domain party or user."`

	AddressType  string `attr:"address_type,size:24,notnull" olap:"dim" comment:"Address classification: PRIMARY, SECONDARY, BILLING, RESIDENTIAL, MAILING, WORK"`
	IsPrimary    bool   `attr:"is_primary" olap:"dim" comment:"True if this is the primary address for the linked entity"`
	AddressLine1 string `attr:"address_line1,size:160,nullable" olap:"ignore" comment:"Primary street, building, or house address line"`
	AddressLine2 string `attr:"address_line2,size:160,nullable" olap:"ignore" comment:"Secondary apartment, suite, locality, or landmark line"`
	AddressLine3 string `attr:"address_line3,size:160,nullable" olap:"ignore" comment:"Optional third address line (e.g., neighborhood, taluk, raion)"`
	City         string `attr:"city,size:64,nullable" olap:"dim" comment:"City, town, or municipality"`
	District     string `attr:"district,size:64,nullable" olap:"dim" comment:"County, district, or raion"`
	State        string `attr:"state,size:32,nullable" olap:"dim" comment:"State, province, oblast, or ostan code (e.g., AL, TN, GA, DEL, KYIV, TEHRAN)"`
	PostalCode   string `attr:"postal_code,size:20,nullable" olap:"dim" comment:"ZIP or postal code"`
	Country      string `attr:"country,size:32,nullable" olap:"dim" comment:"ISO country code or country name (e.g., US, IN, UA, IR)"`
}

// WithAddresses provides polymorphic 1-to-N address linkage via core.address.
type WithAddresses struct {
	Addresses []*Address `rel:"linked_to,nullable"`
}

type Role struct {
	DeletableEntityWithEffective
	shared.HasUnique      `unique:"Code"`
	shared.HasDisplaySpec `fields:"Code,Name" format:"[%s] %s"`
	_                     shared.EntityComment `comment:"System and domain role definitions with lifecycle effectiveness and categorization."`

	Category    string `attr:"category,size:64,notnull" comment:"Category or domain of the role (e.g. SYSTEM, OPERATIONS, CLINICAL, BILLING)"`
	Code        string `attr:"code,size:32,notnull" comment:"Unique role code within tenant (e.g. ADMIN, MANAGER, USER, CLAIMS_ADJUDICATOR)"`
	Name        string `attr:"name,size:128,notnull" comment:"Human-readable display name of the role"`
	Description string `attr:"description,size:512,nullable" comment:"Detailed description of the role's responsibilities and privileges"`
}

// ScopeGroup defines a tenant-specific geographic or organizational territory rollup
// (e.g., SOUTH -> ATLANTIC_SEABOARD, NORTH_INDIA, AREA1) that maps to natural OLTP location codes.
type ScopeGroup struct {
	DeletableEntityWithEffective
	shared.HasUnique      `unique:"Code"`
	shared.HasDisplaySpec `fields:"Kind,Code,Name" format:"[%s] %s - %s"`
	_                     shared.EntityComment `comment:"Tenant-defined geographic or organizational territory/scope rollup mapping to child scope groups and natural OLTP location codes (states, cities, branches, facilities)."`

	Parent     *ScopeGroup   `rel:"belongs_to,nullable" comment:"Optional parent scope group in the tenant hierarchy (e.g., SOUTH -> ATLANTIC_SEABOARD)"`
	Children   []*ScopeGroup `rel:"has_many,nullable" comment:"Child scope groups rolling up into this group"`
	Kind       string        `attr:"kind,size:32,notnull" comment:"Tenant-defined scope classification (e.g., REGION, SEABOARD, ZONE, CIRCLE, AREA, DIVISION)"`
	Code       string        `attr:"code,size:64,notnull" comment:"Unique canonical code within tenant (e.g., SOUTH, ATLANTIC_SEABOARD, NORTH_REGION, AREA1)"`
	Name       string        `attr:"name,size:128,notnull" comment:"Human-readable display name (e.g., Atlantic Seaboard, South Region, Area 1)"`
	States     string        `attr:"states,size:1024,nullable" comment:"Comma-separated natural state/province/oblast/ostan codes included in this scope (e.g., AL,FL,GA,NC,SC,VA or DEL,HR,PB,UP)"`
	Cities     string        `attr:"cities,size:1024,nullable" comment:"Optional comma-separated city/district codes included in this scope"`
	Branches   string        `attr:"branches,size:1024,nullable" comment:"Optional comma-separated bank branch codes included in this scope (e.g., DEL-CP,DEL-SOUTH)"`
	Facilities string        `attr:"facilities,size:1024,nullable" comment:"Optional comma-separated hospital/clinic facility or department codes included in this scope"`
}

// UserRoleAssignment grants a user a Role during an effective [Since, Till] window
// scoped to a ScopeGroup and/or explicit natural location codes.
type UserRoleAssignment struct {
	DeletableEntityWithEffective
	shared.HasDisplaySpec `fields:"User.UserId,Role.Code,ScopeMode" format:"%s -> %s (%s)"`
	_                     shared.HasReadOnlyVirtual `fields:"User.UserId, Role.Code, Role.Name, ScopeGroup.Code, ScopeGroup.Name"`
	_                     shared.EntityComment      `comment:"Temporal, geo/org-scoped role assignment granting a user a specific Role during [Since, Till] over a ScopeGroup or explicit natural location codes."`

	User       *User       `rel:"belongs_to,notnull" comment:"User receiving this temporal role grant"`
	Role       *Role       `rel:"belongs_to,notnull" comment:"Role granted during the [Since, Till] effective window"`
	ScopeGroup *ScopeGroup `rel:"belongs_to,nullable" comment:"Assigned territory/scope group (and all its descendant groups); null if direct codes or tenant-wide"`
	ScopeMode  string      `attr:"scope_mode,size:16,nullable" comment:"How records match this grant: ANY (service/branch/facility or party residence), OPS (operational location only), PARTY (party residence only)"`
	States     string      `attr:"states,size:512,nullable" comment:"Optional direct comma-separated state/province/oblast/ostan codes (e.g., AL or TN) supplementing ScopeGroup"`
	Branches   string      `attr:"branches,size:512,nullable" comment:"Optional direct comma-separated branch codes supplementing ScopeGroup"`
	Facilities string      `attr:"facilities,size:512,nullable" comment:"Optional direct comma-separated facility or department codes supplementing ScopeGroup"`
}

type User struct {
	DeletableEntityWithEffective
	Person
	WithAddresses
	_                     shared.HasOverrides   `type:"Person" fields:"FirstName:notnull,LastName:notnull"`
	shared.HasUnique      `unique:"UserId"`
	shared.HasDisplaySpec `fields:"UserId,FirstName,LastName" format:"%s %s %s"`
	_                     shared.EntityComment `comment:"Represents a system user profile containing core identity and contact details."`

	UserId          string                `attr:"user_id,size:32" comment:"ID of the User"`
	Email           string                `attr:"email,size:128" comment:"Primary email address used for communication and account identification."`
	PrimaryPhone    string                `attr:"primary_phone,size:24,nullable" comment:"Primary contact phone number including country code."`
	SecondaryPhone  string                `attr:"secondary_phone,size:24,nullable" comment:"Optional secondary or alternative contact phone number."`
	Preferences     JSON                  `attr:"preferences,nullable" comment:"User UI preferences JSON (mainTheme, olapTheme, locale)"`
	Roles           []*Role               `rel:"many_to_many,nullable" comment:"Dynamic roles assigned to this user"`
	RoleAssignments []*UserRoleAssignment `rel:"has_many,nullable" comment:"Temporal and geo/org-scoped role assignments for this user"`
	Passwords       []*UserPassword       `rel:"has_many,nullable"`
}

// HasRole checks whether the user holds an active Role matching roleCode.
func (u *User) HasRole(roleCode string) bool {
	if u == nil || roleCode == "" {
		return false
	}
	roleCode = strings.TrimSpace(roleCode)
	for _, r := range u.Roles {
		if r != nil && strings.EqualFold(strings.TrimSpace(r.Code), roleCode) && r.IsActive() {
			return true
		}
	}
	return false
}

type UserGroup struct {
	DeletableEntityWithEffective
	shared.HasUnique      `unique:"Code"`
	shared.HasDisplaySpec `fields:"Code,Name" format:"[%s] %s"`
	_                     shared.EntityComment `comment:"Operational user group for routing, triaging, and managing service requests."`

	Code               string  `attr:"code,size:32,notnull" comment:"Unique group code within the tenant (e.g. CLAIMS_ADJ, IT_OPS, BILLING)"`
	Name               string  `attr:"name,size:128,notnull" comment:"Human-readable display name of the group"`
	Description        string  `attr:"description,size:1024,notnull" comment:"Detailed description of responsibilities and ticket types handled by this group (used by LLM triage)"`
	AssignmentStrategy string  `attr:"assignment_strategy,size:32,notnull" comment:"Within-group assignment mode: SELF_ASSIGN or RANDOM"`
	Manager            *User   `rel:"belongs_to,nullable" comment:"Group manager or lead user authorized to reassign and manage tickets"`
	Users              []*User `rel:"many_to_many,nullable" comment:"Users belonging to this group"`
}

type UserPassword struct {
	EntityWithEffective
	_ shared.EntityComment `comment:"Stores historical and active hashed passwords for a user. Used for security enforcement, including checking against the last N configured passwords to prevent reuse."`

	PasswordHash string `attr:"password_hash,size:255" comment:"The securely cryptographically hashed password string."`
	User         *User  `rel:"belongs_to"`
}

type ReferenceData struct {
	DeletableEntity
	shared.HasUnique      `unique:"Category,Code"`
	shared.HasDisplaySpec `fields:"Category,Code,Label" format:"[%s] %s: %s"`
	_                     shared.EntityComment `comment:"Tenant-tailored reference values mapping canonical codes to display labels."`

	Category   string `attr:"category,size:32,notnull" comment:"Category of reference data: PRIORITY, SEVERITY, STATUS, KIND, etc."`
	Code       string `attr:"code,size:32,notnull" comment:"Canonical system code: P1, CRITICAL, OPEN, etc."`
	Label      string `attr:"label,size:128,notnull" comment:"Tenant display label: Urgent, Outage, etc."`
	DisplaySeq int    `attr:"display_seq,nullable" comment:"Ordering in UI dropdowns"`
	ColorCode  string `attr:"color_code,size:16,nullable" comment:"Hex color or badge variant for UI display"`
}

type Category struct {
	DeletableEntity
	shared.HasUnique      `unique:"Code"`
	shared.HasDisplaySpec `fields:"Code,Name" format:"%s - %s"`
	_                     shared.EntityComment `comment:"Top-level business categorization for service requests."`

	Code          string         `attr:"code,size:32,notnull" comment:"Unique category code"`
	Name          string         `attr:"name,size:128,notnull" comment:"Display name of category"`
	Description   string         `attr:"description,size:512,nullable" comment:"Detailed description"`
	DisplaySeq    int            `attr:"display_seq,nullable" comment:"Ordering index in UI"`
	SubCategories []*SubCategory `rel:"has_many,nullable" comment:"Child sub-categories driven by this category"`
}

type SubCategory struct {
	DeletableEntity
	shared.HasUnique      `unique:"CategoryId,Code"`
	shared.HasDisplaySpec `fields:"Code,Name" format:"%s - %s"`
	_                     shared.EntityComment `comment:"Sub-category filtered by parent category."`

	Category    *Category `rel:"belongs_to,notnull" comment:"Parent category driving this sub-category"`
	Code        string    `attr:"code,size:32,notnull" comment:"Sub-category code"`
	Name        string    `attr:"name,size:128,notnull" comment:"Sub-category display name"`
	Description string    `attr:"description,size:512,nullable" comment:"Detailed description"`
	DisplaySeq  int       `attr:"display_seq,nullable" comment:"Ordering index in UI"`
}

type Product struct {
	DeletableEntityWithEffective
	WithAttachments
	shared.OptionalPolymorphicLink
	shared.HasUnique       `unique:"ProductCode,ProductVersion;EntityTypeName,EntityTypeVersion,EntityId"`
	shared.HasDisplaySpec  `fields:"ProductCode,Name,LifecycleStatus" format:"[%s] %s (%s)"`
	shared.HasSearchParams `fields:"ProductCode,Name,ProductCategory,LifecycleStatus"`
	shared.HasOLAPSpec     `kind:"dimension" mdm_domain:"product" mdm_keys:"ProductCode"`
	_                     shared.EntityComment `comment:"Domain-agnostic master product record carrying shared identity, lifecycle state, effective market window, and polymorphic link to the owning domain product entity."`

	ProductCode     string `attr:"product_code,size:64,notnull" comment:"Unique business code for the product"`
	ProductVersion  uint16 `attr:"product_version,notnull" comment:"Immutable product version number"`
	Name            string `attr:"name,size:150,notnull" comment:"Human-readable product title"`
	Description     string `attr:"description,size:1000,nullable" comment:"Detailed product summary"`
	ProductCategory string `attr:"product_category,size:32,nullable" comment:"High-level classification tag (e.g., POLICY, OPD, IPD, PACKAGE, BANK_PLAN, SKU)"`
	LifecycleStatus string `attr:"lifecycle_status,size:24,notnull" comment:"PLM lifecycle state: DRAFT, IN_REVIEW, APPROVED, ACTIVE, GRANDFATHERED, RETIRED"`
	IsSellable      bool   `attr:"is_sellable" comment:"True if the product can be sold to customers/members"`
	IsPurchasable   bool   `attr:"is_purchasable" comment:"True if the product can be procured from vendors"`
}

type Rate struct {
	DeletableEntityWithEffective
	shared.HasUnique      `unique:"RateCode,EffectivePriority,Since"`
	shared.HasDisplaySpec `fields:"RateCode,Currency,UnitAmount,RatePercent" format:"%s (%s %.2f / %.2f%%)"`
	shared.HasOLAPSpec    `kind:"dimension" mdm_domain:"rate" mdm_keys:"RateCode"`
	_                     shared.EntityComment `comment:"Effective-dated, domain-agnostic rate primitive composable into domain rate sheets for base, tiered, and special periodic pricing."`

	RateCode          string   `attr:"rate_code,size:64,notnull" comment:"Unique rate identifier code"`
	Description       string   `attr:"description,size:256,nullable" comment:"Human-readable description of the rate"`
	Currency          string   `attr:"currency,size:3,notnull" comment:"ISO 4217 currency code (e.g., INR, USD)"`
	UnitAmount        float64  `attr:"unit_amount,precision:18;4" comment:"Monetary unit amount (e.g., consultation fee, base premium, SKU price)"`
	RatePercent       float64  `attr:"rate_percent,precision:7;4" comment:"Percentage rate (e.g., interest rate, margin, fee pct)"`
	UnitOfMeasure     string   `attr:"uom,size:24,notnull" comment:"Rate unit: FLAT, PER_YEAR, PER_DAY, PER_VISIT, PER_UNIT, PERCENT"`
	EffectivePriority int      `attr:"effective_priority,notnull" comment:"Resolution priority when multiple effective windows overlap (0=Base, 10=Tier, 100=Special Periodic)"`
	MinAmount         *float64 `attr:"min_amount,precision:18;4,nullable" comment:"Optional minimum charge or floor"`
	MaxAmount         *float64 `attr:"max_amount,precision:18;4,nullable" comment:"Optional maximum charge or cap"`
}

type ServiceRequest struct {
	DeletableEntity
	WithAttachments
	shared.OptionalPolymorphicLink
	shared.HasUnique       `unique:"RequestNumber"`
	shared.HasDisplaySpec  `fields:"RequestNumber,Title,Status" format:"[%s] %s (%s)"`
	shared.HasSearchParams `fields:"RequestNumber,Title,Status,Priority,OpeningDate"`
	_                     shared.HasReadOnlyVirtual `fields:"AssignedGroup.Code, AssignedGroup.Name, AssignedUser.UserId, Parent.RequestNumber, Parent.Title"`
	_                     shared.EntityComment      `comment:"Service Request / Work Item with self-parenting hierarchy, orchestration policy metadata, notes, and attachments."`

	// Self-referencing Parent/Children
	Parent   *ServiceRequest   `rel:"belongs_to,nullable" comment:"Parent service request if this is a sub-task or child work item"`
	Children []*ServiceRequest `rel:"has_many,nullable" comment:"Child work items or sub-tasks linked to this request"`

	// Declarative Fan-Out / Fan-In Orchestration Metadata (counts are computed dynamically from Children)
	OrchestrationRole string `attr:"orchestration_role,size:16,nullable" comment:"Work tree role: STANDALONE, MASTER, CHILD"`
	CompletionPolicy  string `attr:"completion_policy,size:24,nullable" comment:"Master auto-completion rule: ALL_BLOCKING, ALL_CHILDREN, ANY_ONE, MANUAL"`
	AutoResolveStatus string `attr:"auto_resolve_status,size:24,nullable" comment:"Target status automatically applied to MASTER when CompletionPolicy is satisfied (e.g., RESOLVED, CLOSED)"`
	IsBlocking        bool   `attr:"is_blocking" comment:"When true on a CHILD request, its completion is required before the MASTER auto-resolves"`
	SequenceOrder     int    `attr:"sequence_order,nullable" comment:"Execution wave order among sibling children; equal values execute in parallel"`

	RequestNumber string     `attr:"request_number,size:32,notnull" comment:"Human-readable request identifier"`
	OpeningDate   time.Time  `attr:"opening_date,timestamp,notnull" comment:"When the request was opened"`
	ClosingDate   *time.Time `attr:"closing_date,timestamp,nullable" comment:"When the request was resolved or closed"`

	Kind        string       `attr:"kind,size:32,notnull" comment:"Classification: REQUEST, TASK, INCIDENT, CHANGE"`
	Status      string       `attr:"status,size:32,notnull" comment:"Current status: OPEN, IN_PROGRESS, PENDING, RESOLVED, CLOSED"`
	Severity    string       `attr:"severity,size:32,notnull" comment:"Severity level: CRITICAL, HIGH, MEDIUM, LOW"`
	Priority    string       `attr:"priority,size:32,notnull" comment:"Priority level: P1, P2, P3, P4"`
	Category    *Category    `rel:"belongs_to,nullable" comment:"Associated business category"`
	SubCategory *SubCategory `rel:"belongs_to,nullable" comment:"Associated business sub-category"`

	Title       string `attr:"title,size:255,notnull" comment:"Summary title"`
	Description string `attr:"description,size:4000,nullable" comment:"Detailed description of the request"`

	AssignedGroup *UserGroup `rel:"belongs_to,nullable" comment:"Assigned operational group responsible for this request"`
	AssignedUser  *User      `rel:"belongs_to,nullable" comment:"Assigned system user"`

	Notes []*ServiceRequestNote `rel:"has_many,nullable" comment:"Immutable notes thread on this service request"`
}

type ServiceRequestNote struct {
	Entity                // Creatable only (strictly immutable audit log)
	WithAttachments       // Attachments []*Attachment rel:"linked_to"
	shared.HasDisplaySpec `fields:"CreatedBy,CreatedAt" format:"Note by %s at %s"`
	_                     shared.EntityComment `comment:"Immutable note entry logged on a ServiceRequest with optional attachments."`

	ServiceRequest *ServiceRequest `rel:"belongs_to,notnull" comment:"Parent service request"`
	NoteText       string          `attr:"note_text,size:4000,notnull" comment:"Content of the note"`
}

// UsageLedger is an append-only, sparse OLAP fact table capturing Pipeline.Execute API
// telemetry and Agentic LLM token consumption for accounting and billability.
type UsageLedger struct {
	Entity                // Creatable only (strictly immutable append-only usage fact)
	shared.HasDisplaySpec `fields:"Category,ModuleName,Operation,DurationUs" format:"[%s] %s.%s (%d us)"`
	_                     shared.EntityComment `comment:"Append-only sparse OLAP fact table capturing Pipeline.Execute API telemetry and Agentic LLM token consumption for accounting and billing."`

	OccurredAt    time.Time `attr:"occurred_at,timestamp,notnull" comment:"UTC timestamp when the operation entered execution"`
	OccurredTill  time.Time `attr:"occurred_till,timestamp,notnull" comment:"UTC timestamp when the operation completed, including failures"`
	EventDate     time.Time `attr:"event_date,date,notnull" comment:"UTC calendar date derived from OccurredAt for OLAP daily rollups"`
	Category      string    `attr:"category,size:24,notnull" comment:"Event category: API_EXEC or LLM_CALL"`
	Actor         string    `attr:"actor,size:64,notnull" comment:"Authenticated user ID executing or triggering the operation"`
	ModuleName    string    `attr:"module_name,size:32,notnull" comment:"Target module name (e.g., hcpayer, finrbank, hcprovider, core, agent)"`
	Operation     string    `attr:"operation,size:32,notnull" comment:"Operation verb or action (GET, POST, DELETE, LIBRARY, CHAT, TRIAGE)"`
	TargetName    *string   `attr:"target_name,size:128,nullable" comment:"Target entity/table name or agent flow name"`
	CorrelationId *string   `attr:"correlation_id,size:256,nullable" comment:"Optional session, batch, request, or hierarchical session:promptSequence:loopSequence correlation identifier"`
	StatusCode    int       `attr:"status_code,notnull" comment:"HTTP-equivalent outcome status code"`
	Success       bool      `attr:"success,notnull" comment:"True when the operation completed without error"`
	DurationUs    int64     `attr:"duration_us,notnull" comment:"Total elapsed execution duration in microseconds"`

	// Sparse API_EXEC measures (NULL on LLM_CALL rows)
	BytesIn  *int64 `attr:"bytes_in,nullable" comment:"Incoming request payload size in bytes"`
	BytesOut *int64 `attr:"bytes_out,nullable" comment:"Outgoing response payload size in bytes"`

	// Sparse LLM_CALL measures (NULL on API_EXEC rows)
	Provider       *string `attr:"provider,size:32,nullable" comment:"LLM provider name (e.g., gemini, openai, anthropic, ollama)"`
	Model          *string `attr:"model,size:64,nullable" comment:"Resolved LLM model identifier"`
	IsTenantAPIKey *bool   `attr:"is_tenant_api_key,nullable" comment:"True if executed using tenant-supplied BYOK API key"`
	InputTokens    *int64  `attr:"input_tokens,nullable" comment:"Prompt/input tokens consumed"`
	OutputTokens   *int64  `attr:"output_tokens,nullable" comment:"Completion/output tokens generated"`
	CachedTokens   *int64  `attr:"cached_tokens,nullable" comment:"Cached prompt tokens reported by provider"`
	ThinkingTokens *int64  `attr:"thinking_tokens,nullable" comment:"Reasoning/thinking tokens reported by provider"`
	TotalTokens    *int64  `attr:"total_tokens,nullable" comment:"Total tokens reported across all loops"`
	LoopsExecuted  *int    `attr:"loops_executed,nullable" comment:"Number of ReAct reasoning loops executed"`
	StopReason     *string `attr:"stop_reason,size:32,nullable" comment:"Terminal loop stop reason"`

	Meta JSON `attr:"meta,nullable" comment:"Optional sparse JSON overflow for non-indexed telemetry"`
}
