package shared

import (
	"reflect"
	"strings"
)

const (
	OLAP_TAG             = "olap"
	OLAP_KIND_TAG        = "kind"
	OLAP_MDM_DOMAIN_TAG  = "mdm_domain"
	OLAP_MDM_KEYS_TAG    = "mdm_keys"
	OLAP_MDM_XREF_TAG    = "mdm_xref"
	OLAP_EVENT_DATE_TAG  = "event_date"
	OLAP_STATUS_TAG      = "status"
	OLAP_AGE_BASE_TAG    = "age_base"
	OLAP_PERIOD_KIND_TAG = "period_kind"
	OLAP_SCOPE_COLS_TAG  = "scope_cols"
)

// HasOLAPSpec is a zero-size marker struct embedded in domain models to declare
// OLAP Fact/Dimension semantics, MDM identity keys, cross-domain xrefs, and event/status anchors.
type HasOLAPSpec struct{}

var HASOLAPSPEC_TYPE = reflect.TypeFor[HasOLAPSpec]()

type OLAPKindType string

const (
	OLAPKindAuto      OLAPKindType = ""
	OLAPKindDimension OLAPKindType = "dimension"
	OLAPKindFact      OLAPKindType = "fact"
	OLAPKindIgnore    OLAPKindType = "ignore"
)

type OLAPMDMDomainType string

const (
	OLAPMDMNone     OLAPMDMDomainType = ""
	OLAPMDMParty    OLAPMDMDomainType = "party"
	OLAPMDMSubParty OLAPMDMDomainType = "sub_party"
	OLAPMDMProduct  OLAPMDMDomainType = "product"
	OLAPMDMRate     OLAPMDMDomainType = "rate"
)

type OLAPColumnRole string

const (
	OLAPColAuto      OLAPColumnRole = ""
	OLAPColDimension OLAPColumnRole = "dim"
	OLAPColMeasure   OLAPColumnRole = "measure"
	OLAPColDateDim   OLAPColumnRole = "date_dim"
	OLAPColEventDate OLAPColumnRole = "event_date"
	OLAPColStatus    OLAPColumnRole = "status"
	OLAPColAgeBase   OLAPColumnRole = "age_base"
	OLAPColIgnore    OLAPColumnRole = "ignore"
)

// OLAPTableSpec holds the parsed table-level OLAP metadata for a domain entity.
type OLAPTableSpec struct {
	Kind        OLAPKindType      `json:"kind,omitempty"`
	MDMDomain   OLAPMDMDomainType `json:"mdmDomain,omitempty"`
	MDMKeys     [][]string        `json:"mdmKeys,omitempty"`
	MDMXrefs    map[string]string `json:"mdmXrefs,omitempty"`
	EventDate   string            `json:"eventDate,omitempty"`
	StatusField string            `json:"statusField,omitempty"`
	AgeBase     string            `json:"ageBase,omitempty"`
	PeriodKind  string            `json:"periodKind,omitempty"`
	ScopeCols   []string          `json:"scopeCols,omitempty"`
}

// ParseOLAPSpecTag parses struct tags on a shared.HasOLAPSpec marker field into table.OLAP.
func ParseOLAPSpecTag(field reflect.StructField, table *Table) {
	if table == nil {
		return
	}
	spec := &OLAPTableSpec{
		Kind:        OLAPKindType(strings.ToLower(strings.TrimSpace(field.Tag.Get(OLAP_KIND_TAG)))),
		MDMDomain:   OLAPMDMDomainType(strings.ToLower(strings.TrimSpace(field.Tag.Get(OLAP_MDM_DOMAIN_TAG)))),
		EventDate:   strings.TrimSpace(field.Tag.Get(OLAP_EVENT_DATE_TAG)),
		StatusField: strings.TrimSpace(field.Tag.Get(OLAP_STATUS_TAG)),
		AgeBase:     strings.TrimSpace(field.Tag.Get(OLAP_AGE_BASE_TAG)),
		PeriodKind:  strings.ToLower(strings.TrimSpace(field.Tag.Get(OLAP_PERIOD_KIND_TAG))),
	}

	if scopeRaw := strings.TrimSpace(field.Tag.Get(OLAP_SCOPE_COLS_TAG)); scopeRaw != "" {
		for _, part := range strings.Split(scopeRaw, ",") {
			if col := strings.ToLower(strings.TrimSpace(part)); col != "" {
				spec.ScopeCols = append(spec.ScopeCols, col)
			}
		}
	}

	if keysRaw := strings.TrimSpace(field.Tag.Get(OLAP_MDM_KEYS_TAG)); keysRaw != "" {
		for _, grp := range strings.Split(keysRaw, ";") {
			grp = strings.TrimSpace(grp)
			if grp == "" {
				continue
			}
			var cols []string
			for _, part := range strings.Split(grp, ",") {
				part = strings.TrimSpace(part)
				if part != "" {
					cols = append(cols, part)
				}
			}
			if len(cols) > 0 {
				spec.MDMKeys = append(spec.MDMKeys, cols)
			}
		}
	}

	if xrefRaw := strings.TrimSpace(field.Tag.Get(OLAP_MDM_XREF_TAG)); xrefRaw != "" {
		spec.MDMXrefs = make(map[string]string)
		for _, entry := range strings.Split(xrefRaw, ",") {
			entry = strings.TrimSpace(entry)
			if entry == "" {
				continue
			}
			kv := strings.SplitN(entry, ":", 2)
			if len(kv) == 2 {
				k := strings.ToLower(strings.TrimSpace(kv[0]))
				v := strings.TrimSpace(kv[1])
				if k != "" && v != "" {
					spec.MDMXrefs[k] = v
				}
			}
		}
	}

	table.OLAP = spec
}

// ParseOLAPColumnTag parses the optional `olap:"..."` tag on an attribute field into col.OLAPRole
// and propagates shorthand roles (event_date, status, age_base) onto table.OLAP if not already set.
func ParseOLAPColumnTag(field reflect.StructField, col *Column, table *Table) {
	if col == nil {
		return
	}
	raw := strings.TrimSpace(field.Tag.Get(OLAP_TAG))
	if raw == "" {
		return
	}
	for _, token := range strings.Split(raw, ",") {
		t := OLAPColumnRole(strings.ToLower(strings.TrimSpace(token)))
		switch t {
		case OLAPColDimension, OLAPColMeasure, OLAPColDateDim, OLAPColIgnore:
			col.OLAPRole = t
		case OLAPColEventDate:
			col.OLAPRole = OLAPColDateDim
			if table != nil {
				if table.OLAP == nil {
					table.OLAP = &OLAPTableSpec{}
				}
				if table.OLAP.EventDate == "" {
					table.OLAP.EventDate = col.FieldName
				}
			}
		case OLAPColStatus:
			col.OLAPRole = OLAPColStatus
			if table != nil {
				if table.OLAP == nil {
					table.OLAP = &OLAPTableSpec{}
				}
				if table.OLAP.StatusField == "" {
					table.OLAP.StatusField = col.FieldName
				}
			}
		case OLAPColAgeBase:
			col.OLAPRole = OLAPColDateDim
			if table != nil {
				if table.OLAP == nil {
					table.OLAP = &OLAPTableSpec{}
				}
				if table.OLAP.AgeBase == "" {
					table.OLAP.AgeBase = col.FieldName
				}
			}
		}
	}
}
