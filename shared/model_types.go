package shared

import (
	"database/sql/driver"
	"errors"
	"fmt"
	"log"
	"reflect"
	"strings"
	"sync"
	"time"
	"unicode"
)

type TemporalityType string

const (
	Date      TemporalityType = "date"
	DateTime  TemporalityType = "datetime"
	Timestamp TemporalityType = "timestamp"
)

type CaseSensitiveType string

const (
	CaseInsensitive CaseSensitiveType = "insensitive"
	CaseSensitive   CaseSensitiveType = "sensitive"
	CaseNA          CaseSensitiveType = "na"
)


type Column struct {
	FieldName   string
	ColumnName  string
	IsPK        bool
	IsFK        bool
	IsUnique    bool
	Nullable    bool
	Size        int
	DBType      string
	Min         string
	Max         string
	Precision   int
	Scale       int
	Temporality     TemporalityType
	CaseSensitivity CaseSensitiveType
	OLAPRole        OLAPColumnRole
	GoType          reflect.Type
	Comment         string
	Default         string
	FieldIndex      []int
	SourceType      string `json:"-"`
}

type RelationType string

const (
	BelongsTo  RelationType = "belongs_to"
	HasMany    RelationType = "has_many"
	ManyToMany RelationType = "many_to_many"
	LinkedTo   RelationType = "linked_to"
)

type Relation struct {
	RelatedToType  reflect.Type
	FieldName      string
	TargetTypeName string
	TargetSchema   string
	RelType        RelationType
	JoinTable      string
	ForeignKey     string
	References     string
	Nullable       bool
	FieldIndex     []int
}

type Unique struct {
	FieldNames []string
}

type ReadOnlyVirtualField struct {
	RelationName string       `json:"relationName"`
	SourceField  string       `json:"sourceField"`
	DisplayName  string       `json:"displayName"`
	GoType       reflect.Type `json:"-"`
}

type Table struct {
	Type          reflect.Type
	SchemaName    string
	TableName     string
	TypeName      string
	Columns       []Column
	Relations     []Relation
	Uniques       []Unique
	DisplayFields []string
	DisplayFormat string
	SearchParams  []string               `json:"searchParams,omitempty"`
	VirtualFields []ReadOnlyVirtualField `json:"virtualFields,omitempty"`
	OLAP          *OLAPTableSpec         `json:"olap,omitempty"`
	Comment       string
	Loaded        bool
}

type TableBlueprint struct {
	TableName string
	Columns   []ColumnBlueprint
	Relations []RelationBlueprint
	Uniques   []Unique
	Comment   string
}

type ColumnBlueprint struct {
	FieldName   string
	ColumnName  string
	IsPK        bool
	IsFK        bool
	IsUnique    bool
	Nullable    bool
	Size        int
	Precision   int
	Scale       int
	Temporality TemporalityType
	CaseSensitivity CaseSensitiveType
	GoType      string
	Comment     string
}

type RelationBlueprint struct {
	TargetType   string
	FieldName    string
	TargetSchema string
	RelType      RelationType
	JoinTable    string
	ForeignKey   string
	References   string
}

func (t *Table) ToBlueprint() TableBlueprint {
	bp := TableBlueprint{
		TableName: t.TableName,
		Comment:   t.Comment,
		Uniques:   t.Uniques,
	}

	bp.Columns = make([]ColumnBlueprint, 0, len(t.Columns))
	for _, c := range t.Columns {
		bp.Columns = append(bp.Columns, ColumnBlueprint{
			FieldName:   c.FieldName,
			ColumnName:  c.ColumnName,
			IsPK:        c.IsPK,
			IsFK:        c.IsFK,
			IsUnique:    c.IsUnique,
			Nullable:    c.Nullable,
			Size:        c.Size,
			Precision:   c.Precision,
			Scale:       c.Scale,
			Temporality: c.Temporality,
			CaseSensitivity: c.CaseSensitivity,
			GoType:      c.GoType.String(),
			Comment:     c.Comment,
		})
	}

	bp.Relations = make([]RelationBlueprint, 0, len(t.Relations))
	for _, r := range t.Relations {
		bp.Relations = append(bp.Relations, RelationBlueprint{
			TargetType:   r.TargetTypeName,
			FieldName:    r.FieldName,
			TargetSchema: r.TargetSchema,
			RelType:      r.RelType,
			JoinTable:    r.JoinTable,
			ForeignKey:   r.ForeignKey,
			References:   r.References,
		})
	}

	return bp
}

func (t *Table) FullTableName() string {
	if t.SchemaName != "" {
		return fmt.Sprintf("%s.%s", t.SchemaName, t.TableName)
	}
	return t.TableName
}

func (t *Table) FindRelation(relationName string) (*Relation, bool) {
	if t == nil || len(t.Relations) == 0 {
		return nil, false
	}
	for i := range t.Relations {
		if strings.EqualFold(t.Relations[i].FieldName, relationName) {
			return &t.Relations[i], true
		}
	}
	for i := range t.Relations {
		if strings.EqualFold(t.Relations[i].TargetTypeName, relationName) {
			return &t.Relations[i], true
		}
	}
	return nil, false
}

func (c *Column) IsCaseInsensitive() bool {
	if c.CaseSensitivity == CaseInsensitive {
		return true
	}
	if c.CaseSensitivity == "" && c.GoType != nil {
		t := c.GoType
		if t.Kind() == reflect.Pointer {
			t = t.Elem()
		}
		return t.Kind() == reflect.String
	}
	return false
}

func (c *Column) IsCaseSensitive() bool {
	return c.CaseSensitivity == CaseSensitive
}

func (t *Table) GetColumn(fieldName string, columnName string) (c Column, found bool) {
	if fieldName == "" && columnName == "" {
		return
	}
	for i := 0; !found && i < len(t.Columns); i++ {
		c = t.Columns[i]
		if fieldName == "" {
			found = c.ColumnName == columnName
		} else if columnName == "" {
			found = c.FieldName == fieldName
		} else {
			found = c.FieldName == fieldName && strings.EqualFold(c.ColumnName, columnName)
		}
	}
	return c, found
}

func (t *Table) GetColumnName(fieldName string) string {
	if c, found := t.GetColumn(fieldName, ""); found {
		return c.ColumnName
	}
	return ""
}

func (t *Table) IsTenanted() bool {
	return !(strings.EqualFold(t.SchemaName, "core") && strings.EqualFold(t.TableName, "tenant"))
}

func (t *Table) GetTenantCol() (c Column, found bool) {
	if t.IsTenanted() {
		return t.GetColumn("", "tenant_id")
	}
	return
}

func (t *Table) IsPolymorphic() bool {
	if t == nil || t.Type == nil {
		return false
	}
	return reflect.PointerTo(t.Type).Implements(POLYMORPHIC_TYPE) || t.Type.Implements(POLYMORPHIC_TYPE)
}

func (t *Table) AddForeignColumnIfNotExisting(rel Relation, goType reflect.Type) {
	fkColName := rel.ForeignKey
	for _, col := range t.Columns {
		if col.ColumnName == fkColName {
			return
		}
	}

	t.Columns = append(t.Columns, Column{
		FieldName:  ToPascalCase(fkColName),
		ColumnName: fkColName,
		IsPK:       false,
		IsFK:       true,
		Nullable:   rel.Nullable,
		GoType:     goType,
		FieldIndex: rel.FieldIndex,
		Comment:    fmt.Sprintf("Foreign key to %s.%s", rel.TargetSchema, ToSnakeCase(rel.TargetTypeName)),
	})
}

func (t *Table) PrintSchemaDetails(logger any) {
	visited := make(map[string]bool)
	t.PrintRecursive(logger, "", visited)
}

func (t *Table) PrintRecursive(logger any, indent string, visited map[string]bool) {
	if logger == nil {
		return
	}
	schemaKey := t.SchemaName + "." + t.TableName
	if visited[schemaKey] {
		log.Printf("%s[Table] %s (Already Visited / Cyclic)", indent, schemaKey)
		return
	}
	visited[schemaKey] = true

	log.Printf("%s[Table] Schema: %s | Table: %s | Comment: %s", indent, t.SchemaName, t.TableName, t.Comment)

	for _, col := range t.Columns {
		pkStr := ""
		if col.IsPK {
			pkStr = " [PK]"
		}
		fkStr := ""
		if col.IsFK {
			fkStr = " [FK]"
		}
		nullStr := ""
		if col.Nullable {
			nullStr = " (Nullable)"
		}

		log.Printf("%s  -> [Column] Field: %s | Column: %s%s%s%s", indent, col.FieldName, col.ColumnName, pkStr, fkStr, nullStr)
	}

	for _, rel := range t.Relations {
		joinInfo := ""
		if rel.JoinTable != "" {
			joinInfo = fmt.Sprintf(" | JoinTable: %s", rel.JoinTable)
		}

		log.Printf("%s  -> [Relation] Field: %s | Type: %s | Target: %s.%s (FK: %s, Ref: %s)%s",
			indent, rel.FieldName, rel.RelType, rel.TargetSchema, rel.TargetTypeName, rel.ForeignKey, rel.References, joinInfo)
	}
}

func (table *Table) ParseReadOnlyVirtual(t reflect.Type, tagVal string) {
	for _, entry := range strings.Split(tagVal, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ".")
		if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
			continue
		}
		relName := strings.TrimSpace(parts[0])
		attrName := strings.TrimSpace(parts[1])
		if relName == "" || attrName == "" {
			continue
		}
		if len(table.VirtualFields) >= MAX_READ_ONLY_VIRTUAL_FIELDS {
			continue
		}
		table.VirtualFields = append(table.VirtualFields, ReadOnlyVirtualField{
			RelationName: relName,
			SourceField:  attrName,
			DisplayName:  fmt.Sprintf("%s: %s", relName, attrName),
		})
	}
}

// ParseSearchParams parses a CSV of Go attribute names (direct or 1-level Rel.Attr)
// from a HasSearchParams `fields:"..."` struct tag, deduplicating and capping at MAX_SEARCH_PARAMS.
func (table *Table) ParseSearchParams(tagVal string) {
	seen := make(map[string]bool, len(table.SearchParams))
	for _, existing := range table.SearchParams {
		seen[strings.ToLower(existing)] = true
	}
	for _, entry := range strings.Split(tagVal, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		parts := strings.Split(entry, ".")
		if len(parts) > 2 {
			continue
		}
		if len(parts) == 2 {
			relName := strings.TrimSpace(parts[0])
			attrName := strings.TrimSpace(parts[1])
			if relName == "" || attrName == "" {
				continue
			}
			entry = relName + "." + attrName
		}
		key := strings.ToLower(entry)
		if seen[key] {
			continue
		}
		if len(table.SearchParams) >= MAX_SEARCH_PARAMS {
			break
		}
		seen[key] = true
		table.SearchParams = append(table.SearchParams, entry)
	}
}

func ToSnakeCase(s string) string {
	var b strings.Builder
	for i, r := range s {
		if unicode.IsUpper(r) {
			if i > 0 {
				b.WriteRune('_')
			}
			b.WriteRune(unicode.ToLower(r))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func ToPascalCase(s string) string {
	var b strings.Builder
	for _, p := range s {
		if p == '_' {
			b.WriteRune('_')
		} else {
			break
		}
	}
	for seq := range strings.SplitSeq(s, "_") {
		for i, r := range strings.TrimSpace(seq) {
			if i == 0 {
				b.WriteRune(unicode.ToUpper(r))
			} else {
				b.WriteRune(r)
			}
		}
	}

	return b.String()
}

// --- Base Domain Entity Capabilities ---

type Creatable struct {
	Id          uint64    `attr:"id,pk" comment:"Primary key for the entity"`
	TypeName    string    `attr:"type_name,size:64" comment:"The fully qualified name of the entity. e.g. core.Tenant"`
	TypeVersion uint16    `attr:"type_version" comment:"The version of the type. e.g. 1"`
	CreatedBy   string    `attr:"created_by" comment:"The userid of the user that created this entity"`
	CreatedAt   time.Time `attr:"created_at,timestamp" comment:"The moment when this entity was created"`
	Version     uint64    `attr:"version" comment:"The version of this entity.  This is used for optimistic lock for updatable entities"`
}

type Updatable struct {
	LastUpdatedAt time.Time `attr:"last_updated_at,timestamp,nullable" comment:"The moment this entity was last updated."`
	LastUpdatedBy string    `attr:"last_updated_by,nullable" comment:"The userid of the user that last updated this entity"`
}

type Deletable struct {
	DeactivatedOn *time.Time `attr:"deactivated_on,nullable,timestamp" comment:"The moment this entity was soft-deleted.  Null means the entity is active."`
	Active        bool       `attr:"active" comment:"A soft delete marker.  True means the entity is active; False means its deleted."`
}

func (c Creatable) GetId() uint64           { return c.Id }
func (c Creatable) GetTypeName() string     { return c.TypeName }
func (c Creatable) GetTypeVersion() uint16  { return c.TypeVersion }
func (c Creatable) GetCreatedBy() string    { return c.CreatedBy }
func (c Creatable) GetCreatedAt() time.Time { return c.CreatedAt }
func (c Creatable) GetVersion() uint64      { return c.Version }

func (c Creatable) GetIdAttrName() string          { return ID_ATTR_NAME }
func (c Creatable) GetTypeNameAttrName() string    { return TYPE_NAME_ATTR_NAME }
func (c Creatable) GetTypeVersionAttrName() string { return TYPE_VERSION_ATTR_NAME }
func (c Creatable) GetCreatedByAttrName() string   { return CREATED_BY_ATTR_NAME }
func (c Creatable) GetCreatedAtAttrName() string   { return CREATED_AT_ATTR_NAME }
func (c Creatable) GetVersionAttrName() string     { return VERSION_ATTR_NAME }

func (u Updatable) IsUpdatable() bool           { return true }
func (u Updatable) GetLastUpdatedBy() string    { return u.LastUpdatedBy }
func (u Updatable) GetLastUpdatedAt() time.Time { return u.LastUpdatedAt }

func (u Updatable) GetLastUpdatedByAttrName() string { return LAST_UPDATED_BY_ATTR_NAME }
func (u Updatable) GetLastUpdatedAtAttrName() string { return LAST_UPDATED_AT_ATTR_NAME }

func (d Deletable) IsDeletable() bool            { return true }
func (d Deletable) IsDeleted() bool              { return !d.Active }
func (d Deletable) IsActive() bool               { return d.Active }
func (d Deletable) GetDeactivatedOn() *time.Time { return d.DeactivatedOn }

func (d Deletable) GetActiveAttrName() string        { return ACTIVE_ATTR_NAME }
func (d Deletable) GetDeactivatedOnAttrName() string { return DEACTIVATED_ON_ATTR_NAME }

type Entity struct {
	Creatable
}

type UpdatableEntity struct {
	Entity
	Updatable
}

type DeletableEntity struct {
	UpdatableEntity
	Deletable
}

type HasUnique struct{}

var HASUNIQUE_TYPE = reflect.TypeFor[HasUnique]()

type HasDisplaySpec struct{}

var HASDISPLAYSPEC_TYPE = reflect.TypeFor[HasDisplaySpec]()

type HasSearchParams struct{}

var HASSEARCHPARAMS_TYPE = reflect.TypeFor[HasSearchParams]()

type HasReadOnlyVirtual struct{}

var HASREADONLYVIRTUAL_TYPE = reflect.TypeFor[HasReadOnlyVirtual]()

type HasOverrides struct{}

var HASOVERRIDES_TYPE = reflect.TypeFor[HasOverrides]()

const MAX_READ_ONLY_VIRTUAL_FIELDS = 8
const MAX_SEARCH_PARAMS = 5

type HasEffective interface {
	GetSince() time.Time
	GetTill() *time.Time
	IsBetween(moment time.Time) bool
}

type Effective struct {
	Since time.Time  `attr:"since" comment:"The effective since for this entity.  Applicable to entities which have effective time ranges."`
	Till  *time.Time `attr:"till,nullable" comment:"The effective till for this entity. Applicable to entities which have effective time ranges."`
}

func (e *Effective) GetSince() time.Time {
	return e.Since
}

func (e *Effective) GetTill() *time.Time {
	return e.Till
}

func (e *Effective) IsBetween(moment time.Time) bool {
	if e.Till != nil {
		return !e.Since.After(moment) && !e.Till.Before(moment)
	}
	return !e.Since.After(moment)
}

type IsEntity interface {
	GetId() uint64
	GetVersion() uint64
	GetCreatedAt() time.Time
	GetCreatedBy() string
}

type EntityComment struct{}

var ENTITYCOMMENT_TYPE = reflect.TypeFor[EntityComment]()

type IsVersionedType interface {
	GetTypeName() string
	GetTypeVersion() uint16
}

var VERSIONED_TYPE = reflect.TypeFor[IsVersionedType]()

type IsUpdatable interface {
	IsUpdatable() bool
}

var UPDATABLE_TYPE = reflect.TypeFor[Updatable]()

type IsDeletable interface {
	GetDeactivatedOn() *time.Time
	GetActiveAttrName() string
	IsActive() bool
	IsDeleted() bool
}

var DELETABLE_TYPE = reflect.TypeFor[Deletable]()

type IsVersioned interface {
	GetVersionAttrName() string
	GetVersion() uint64
}

type Polymorphic interface {
	GetEntityTypeName() string
	GetEntityTypeVersion() uint16
	GetEntityId() uint64
}

type PolymorphicSetter interface {
	SetPolymorphicLink(typeName string, version uint16, id uint64)
}

var POLYMORPHIC_TYPE = reflect.TypeFor[Polymorphic]()

// PolymorphicLink is an embeddable trait providing mandatory polymorphic reference
// columns and satisfying both Polymorphic and PolymorphicSetter.
type PolymorphicLink struct {
	EntityTypeName    string `attr:"entity_type_name,size:64,notnull" comment:"The qualified type name of the linked entity"`
	EntityTypeVersion uint16 `attr:"entity_type_version,notnull" comment:"The type version of the linked entity"`
	EntityId          uint64 `attr:"entity_id,notnull" comment:"The primary key ID of the linked entity"`
}

func (p PolymorphicLink) GetEntityTypeName() string    { return p.EntityTypeName }
func (p PolymorphicLink) GetEntityTypeVersion() uint16 { return p.EntityTypeVersion }
func (p PolymorphicLink) GetEntityId() uint64          { return p.EntityId }

func (p *PolymorphicLink) SetPolymorphicLink(typeName string, version uint16, id uint64) {
	p.EntityTypeName = typeName
	p.EntityTypeVersion = version
	p.EntityId = id
}

// OptionalPolymorphicLink is an embeddable trait providing nullable polymorphic reference
// columns and satisfying both Polymorphic and PolymorphicSetter.
type OptionalPolymorphicLink struct {
	EntityTypeName    string `attr:"entity_type_name,size:64,nullable" comment:"Optional qualified type name of the linked entity"`
	EntityTypeVersion uint16 `attr:"entity_type_version,nullable" comment:"Optional type version of the linked entity"`
	EntityId          uint64 `attr:"entity_id,nullable" comment:"Optional primary key ID of the linked entity"`
}

func (p OptionalPolymorphicLink) GetEntityTypeName() string    { return p.EntityTypeName }
func (p OptionalPolymorphicLink) GetEntityTypeVersion() uint16 { return p.EntityTypeVersion }
func (p OptionalPolymorphicLink) GetEntityId() uint64          { return p.EntityId }

func (p *OptionalPolymorphicLink) SetPolymorphicLink(typeName string, version uint16, id uint64) {
	p.EntityTypeName = typeName
	p.EntityTypeVersion = version
	p.EntityId = id
}

type Initializer interface {
	Init(actor string, now time.Time) Err
}

type VersionedTypeInitializer interface {
	InitTypeDetails(typeName string, typeVersion uint16)
}

func sanitizeInit(actor string, now time.Time) (string, time.Time, error) {
	actor = strings.TrimSpace(actor)
	if actor == "" {
		return "", time.Time{}, errors.New("actor cannot be empty")
	}
	if now.IsZero() {
		now = time.Now()
	}
	return actor, now, nil
}

func (c *Creatable) InitTypeDetails(typeName string, typeVersion uint16) {
	c.TypeName = typeName
	c.TypeVersion = typeVersion
}

func (c *Creatable) Init(actor string, now time.Time) Err {
	actor, now, err := sanitizeInit(actor, now)
	if err != nil {
		return AsErr(ErrSystem, err)
	}
	c.CreatedAt = now
	c.CreatedBy = actor
	c.Version = 1
	return nil
}

func (u *Updatable) Init(actor string, now time.Time) Err {
	actor, now, err := sanitizeInit(actor, now)
	if err != nil {
		return AsErr(ErrSystem, err)
	}
	u.LastUpdatedAt = now
	u.LastUpdatedBy = actor
	return nil
}

func (d *Deletable) Init(_ string, _ time.Time) Err {
	d.DeactivatedOn = nil
	d.Active = true
	return nil
}

func (e *Entity) Init(actor string, now time.Time) Err {
	return e.Creatable.Init(actor, now)
}

func (e *UpdatableEntity) Init(actor string, now time.Time) Err {
	if cerr := e.Creatable.Init(actor, now); cerr != nil {
		return cerr
	}
	return e.Updatable.Init(actor, now)
}

func (e *DeletableEntity) Init(actor string, now time.Time) Err {
	if cerr := e.Creatable.Init(actor, now); cerr != nil {
		return cerr
	}
	if cerr := e.Updatable.Init(actor, now); cerr != nil {
		return cerr
	}
	return e.Deletable.Init(actor, now)
}

// Blob represents raw binary data (BLOB).
type Blob []byte

func (b Blob) Value() (driver.Value, error) {
	if b == nil {
		return nil, nil
	}
	return []byte(b), nil
}

func (b *Blob) Scan(src any) error {
	if src == nil {
		*b = nil
		return nil
	}
	switch s := src.(type) {
	case []byte:
		*b = append([]byte(nil), s...)
		return nil
	case string:
		*b = []byte(s)
		return nil
	default:
		return fmt.Errorf("cannot scan %T into Blob", src)
	}
}

// Clob represents large character text data (CLOB).
type Clob string

func (c Clob) Value() (driver.Value, error) {
	return string(c), nil
}

func (c *Clob) Scan(src any) error {
	if src == nil {
		*c = ""
		return nil
	}
	switch s := src.(type) {
	case string:
		*c = Clob(s)
		return nil
	case []byte:
		*c = Clob(string(s))
		return nil
	default:
		return fmt.Errorf("cannot scan %T into Clob", src)
	}
}

var BLOB_TYPE = reflect.TypeFor[Blob]()
var POINTER_BLOB_TYPE = reflect.TypeFor[*Blob]()
var CLOB_TYPE = reflect.TypeFor[Clob]()
var POINTER_CLOB_TYPE = reflect.TypeFor[*Clob]()

// --- Zero-Side-Effect Model Type Registration ---
// Domain model packages (dmodels/*model) register their root reflect.Types here during init()
// without triggering env loading, database connections, or logging initialization.

type ModelRegistration struct {
	ModelName string
	RootTypes []reflect.Type
}

var (
	modelRegsMu sync.RWMutex
	modelRegs   = make(map[string]ModelRegistration)
	entityTypes = make(map[string]reflect.Type)
)

// RegisterModelTypes records a domain model's root struct types and indexes all reachable
// entity structs in memory so both the central server (dmodelcore) and tenant hook processes
// can resolve concrete Go struct types by name with zero side effects.
func RegisterModelTypes(modelName string, types ...reflect.Type) {
	modelRegsMu.Lock()
	defer modelRegsMu.Unlock()
	modelRegs[modelName] = ModelRegistration{
		ModelName: modelName,
		RootTypes: types,
	}
	visited := make(map[reflect.Type]bool)
	for _, t := range types {
		walkAndIndexEntityTypes(t, visited)
	}
}

func walkAndIndexEntityTypes(t reflect.Type, visited map[reflect.Type]bool) {
	for t != nil && (t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice || t.Kind() == reflect.Array) {
		t = t.Elem()
	}
	if t == nil || t.Kind() != reflect.Struct || visited[t] {
		return
	}
	visited[t] = true

	if reflect.PointerTo(t).Implements(VERSIONED_TYPE) || t.Implements(VERSIONED_TYPE) {
		typeName := t.Name()
		snakeTypeName := ToSnakeCase(typeName)
		compactTypeName := strings.ReplaceAll(snakeTypeName, "_", "")

		entityTypes[typeName] = t
		entityTypes[snakeTypeName] = t
		entityTypes[strings.ToLower(typeName)] = t
		entityTypes[compactTypeName] = t

		if pkg := t.PkgPath(); pkg != "" {
			parts := strings.Split(pkg, "/")
			shortPkg := parts[len(parts)-1]
			schema := ToSnakeCase(strings.TrimSuffix(shortPkg, MODEL_SUFFIX))

			for _, key := range []string{
				shortPkg + "." + typeName,
				strings.ToLower(shortPkg + "." + typeName),
				fmt.Sprintf("%s.%s", schema, typeName),
				strings.ToLower(fmt.Sprintf("%s.%s", schema, typeName)),
				fmt.Sprintf("%s.%s", schema, snakeTypeName),
				fmt.Sprintf("%s.%s", schema, compactTypeName),
			} {
				entityTypes[key] = t
			}
		}
	}

	for i := 0; i < t.NumField(); i++ {
		f := t.Field(i)
		if f.Anonymous || f.Tag.Get("rel") != "" {
			walkAndIndexEntityTypes(f.Type, visited)
		}
	}
}

// GetRegisteredModelTypes returns all registered domain model root types.
func GetRegisteredModelTypes() map[string]ModelRegistration {
	modelRegsMu.RLock()
	defer modelRegsMu.RUnlock()
	out := make(map[string]ModelRegistration, len(modelRegs))
	for k, v := range modelRegs {
		out[k] = v
	}
	return out
}

// ResolveEntityType resolves a concrete domain model reflect.Type by entity name or qualified name.
func ResolveEntityType(name string) (reflect.Type, bool) {
	modelRegsMu.RLock()
	defer modelRegsMu.RUnlock()
	trimmed := strings.TrimSpace(name)
	if t, ok := entityTypes[trimmed]; ok {
		return t, true
	}
	clean := strings.ToLower(trimmed)
	if t, ok := entityTypes[clean]; ok {
		return t, true
	}
	noUnderscore := strings.ReplaceAll(clean, "_", "")
	if t, ok := entityTypes[noUnderscore]; ok {
		return t, true
	}
	if idx := strings.LastIndex(clean, "."); idx != -1 {
		suffix := clean[idx+1:]
		if t, ok := entityTypes[suffix]; ok {
			return t, true
		}
		if t, ok := entityTypes[strings.ReplaceAll(suffix, "_", "")]; ok {
			return t, true
		}
	}
	return nil, false
}
