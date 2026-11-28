package shared

import (
	"context"
	"fmt"
	"net/http"
	"reflect"
	"strings"
	"sync"
	"time"
)

const (
	MNEMONIC = "mnemonic"

	MODEL_SUFFIX     = "model"
	LEN_MODEL_SUFFIX = len(MODEL_SUFFIX)

	ID_ATTR_NAME              = "Id"
	TYPE_NAME_ATTR_NAME       = "TypeName"
	TYPE_VERSION_ATTR_NAME    = "TypeVersion"
	CREATED_AT_ATTR_NAME      = "CreatedAt"
	CREATED_BY_ATTR_NAME      = "CreatedBy"
	VERSION_ATTR_NAME         = "Version"
	DEACTIVATED_ON_ATTR_NAME  = "DeactivatedOn"
	ACTIVE_ATTR_NAME          = "Active"
	LAST_UPDATED_AT_ATTR_NAME = "LastUpdatedAt"
	LAST_UPDATED_BY_ATTR_NAME = "LastUpdatedBy"
	MNEMONIC_ATTR_NAME        = "Mnemonic"
	SINCE_ATTR_NAME           = "Since"
	TILL_ATTR_NAME            = "Till"

	TENANT_ATTR_NAME            = "Tenant"
	TENANT_ID_ATTR_NAME         = TENANT_ATTR_NAME + ID_ATTR_NAME
	NOT_DEACTIVATED_DATE_STRING = "0001-01-01 00:00:01"
	UNDERSCORE_RUNE             = '_'
	UNDERSCORE_STRING           = "_"

	ErrSystem              = "ErrSystem"
	ErrInvalidMnemonic     = "ErrInvalidMnemonic"
	ErrInvalidName         = "ErrInvalidName"
	ErrNameRegistered      = "ErrNameRegistered"
	ErrNotFound            = "ErrNotFound"
	ErrMissingEnviron      = "ErrMissingEnviron"
	ErrReadingEnvFile      = "ErrReadingEnvFile"
	ErrInvalidValue        = "ErrInvalidValue"
	ErrInvalidDatabase     = "ErrInvalidDatabase"
	ErrUnsupportedDatabase = "ErrUnsupportedDatabase"
	ErrUser                = "ErrUser"
	ErrIndeterminate       = "ErrIndeterminate"
)

// TypedContextKey is a compile-time typed key for context.Context values.
// Two keys with different Name or different T are distinct in context.Context.
type TypedContextKey[T any] struct {
	Name string
}

// WithValue stores val under key in ctx, enforcing at compile time that val matches key's type T.
func WithValue[T any](ctx context.Context, key TypedContextKey[T], val T) context.Context {
	return context.WithValue(ctx, key, val)
}

// GetValue retrieves the value stored under key from ctx with compile-time type safety.
func GetValue[T any](ctx context.Context, key TypedContextKey[T]) (T, bool) {
	if ctx == nil {
		var zero T
		return zero, false
	}
	v, ok := ctx.Value(key).(T)
	return v, ok
}

var (
	UserIdKey         = TypedContextKey[string]{Name: "userid"}
	TenantLocaleKey   = TypedContextKey[string]{Name: "tenantLocale"}
	TenantMnemonicKey = TypedContextKey[string]{Name: "tenantMnemonic"}
	CaseSensitiveKey  = TypedContextKey[bool]{Name: "caseSensitive"}
	IncludeDeletedKey = TypedContextKey[bool]{Name: "includeDeleted"}
)

func WithTenantMnemonic(ctx context.Context, mnemonic string) context.Context {
	return WithValue(ctx, TenantMnemonicKey, mnemonic)
}

func GetTenantMnemonic(ctx context.Context) (string, bool) {
	return GetValue(ctx, TenantMnemonicKey)
}

func WithUserId(ctx context.Context, userId string) context.Context {
	return WithValue(ctx, UserIdKey, userId)
}

func GetUserId(ctx context.Context) (string, bool) {
	return GetValue(ctx, UserIdKey)
}

func WithCaseSensitive(ctx context.Context, isSensitive bool) context.Context {
	return WithValue(ctx, CaseSensitiveKey, isSensitive)
}

func IsCaseSensitive(ctx context.Context) bool {
	v, _ := GetValue(ctx, CaseSensitiveKey)
	return v
}

func WithIncludeDeleted(ctx context.Context, includeDeleted bool) context.Context {
	return WithValue(ctx, IncludeDeletedKey, includeDeleted)
}

func IsIncludeDeleted(ctx context.Context) bool {
	v, _ := GetValue(ctx, IncludeDeletedKey)
	return v
}

func WithLocale(ctx context.Context, locale string) context.Context {
	return WithValue(ctx, TenantLocaleKey, locale)
}

func GetLocale(ctx context.Context) string {
	v, _ := GetValue(ctx, TenantLocaleKey)
	return v
}

func WithIdentity(ctx context.Context, mnemonic, userId, locale string) context.Context {
	if v := strings.TrimSpace(mnemonic); v != "" {
		ctx = WithTenantMnemonic(ctx, mnemonic)
	}
	if v := strings.TrimSpace(userId); v != "" {
		ctx = WithUserId(ctx, v)
	}
	ctx = WithLocale(ctx, strings.TrimSpace(locale))
	return ctx
}

// --- Entity Capability Interfaces ---

type EntityType interface {
	GetId() uint64
	GetTypeName() string
	GetTypeVersion() uint16
	GetCreatedBy() string
	GetCreatedAt() time.Time
	GetVersion() uint64
	GetVersionAttrName() string
}

type UpdatableEntityType interface {
	EntityType
	IsUpdatable() bool
	GetLastUpdatedBy() string
	GetLastUpdatedAt() time.Time
}

type DeletableEntityType interface {
	UpdatableEntityType
	IsActive() bool
	GetDeactivatedOn() time.Time
	GetActiveAttrName() string
}

var ENTITY_TYPE = reflect.TypeFor[EntityType]()
var UPDATABLE_ENTITY_TYPE = reflect.TypeFor[UpdatableEntityType]()
var DELETABLE_ENTITY_TYPE = reflect.TypeFor[DeletableEntityType]()

// --- Standardized Error Contract ---

type Err interface {
	Error() string
	ForHttp() (int, string)
	Code() string
	Cause() error
}

type Info struct {
	message strings.Builder
	cause   error
	details map[string]any
}

type Error struct {
	code string
	Info
}

func (e Error) Code() string {
	return e.code
}

func (e Error) Cause() error {
	return e.cause
}

func (e Error) ForHttp() (code int, message string) {
	message = e.message.String()
	errorsMu.RLock()
	ed, ok := errorsRegistry[e.code]
	errorsMu.RUnlock()
	if !ok {
		code = http.StatusInternalServerError
		if message == "" {
			message = "System error"
		}
	} else {
		code = ed.HttpStatus
		if message == "" {
			message = ed.DefaultMessage
		}
	}
	return
}

func (e Error) Error() string {
	sw := strings.Builder{}
	sw.WriteString("|")
	if e.code == "" {
		sw.WriteString(ErrIndeterminate)
	} else {
		sw.WriteString(e.code)
	}
	if e.message.Len() != 0 {
		sw.WriteString("[")
		sw.WriteString(e.message.String())
		sw.WriteString("]")
	}
	if e.cause != nil {
		sw.WriteString("[")
		sw.WriteString(e.cause.Error())
		sw.WriteString("]")
	}
	sw.WriteString("|")
	return sw.String()
}

type ErrorDef struct {
	HttpStatus     int
	DefaultMessage string
	_              struct{}
}

var (
	errorsRegistry = make(map[string]ErrorDef)
	errorsMu       sync.RWMutex
)

func RegisterErrors(registry map[string]ErrorDef) {
	errorsMu.Lock()
	defer errorsMu.Unlock()
	for code, def := range registry {
		errorsRegistry[code] = def
	}
}

func ResolveHttpStatus(code string) int {
	errorsMu.RLock()
	defer errorsMu.RUnlock()
	if def, ok := errorsRegistry[code]; ok {
		return def.HttpStatus
	}
	return http.StatusInternalServerError
}

func GetDefaultMessage(code string) string {
	errorsMu.RLock()
	defer errorsMu.RUnlock()
	if def, ok := errorsRegistry[code]; ok {
		return def.DefaultMessage
	}
	return "An unexpected error occurred"
}

func GetErrorDef(code string) ErrorDef {
	errorsMu.RLock()
	defer errorsMu.RUnlock()
	if def, ok := errorsRegistry[code]; ok {
		return def
	}
	return ErrorDef{HttpStatus: http.StatusInternalServerError, DefaultMessage: "Internal server error"}
}

func merge(src, dest Info) Info {
	if m := strings.TrimSpace(src.message.String()); m != "" {
		if dest.message.Len() == 0 {
			dest.message.WriteString(src.message.String())
		} else {
			dest.message.WriteString("|, ")
			dest.message.WriteString(src.message.String())
		}
	}
	if src.cause != nil {
		dest.cause = src.cause
	}
	if src.details != nil {
		if dest.details == nil {
			dest.details = make(map[string]any, 0)
		}
		for k, v := range src.details {
			dest.details[k] = v
		}
	}
	return dest
}

func createErr(code string, args ...Info) Err {
	info := Info{}
	for _, arg := range args {
		info = merge(arg, info)
	}
	return Error{code: strings.TrimSpace(code), Info: info}
}

func AsErr(code string, args ...any) Err {
	info := Info{}
	messages := make([]string, 0)
	for _, v := range args {
		if v == nil {
			continue
		}
		if v, ok := v.(Err); ok {
			return v
		}
		if v, ok := v.(error); ok {
			info.cause = v
			continue
		}
		if v, ok := v.(string); ok {
			if v = strings.TrimSpace(v); v != "" {
				messages = append(messages, v)
			}
			continue
		}
		messages = append(messages, fmt.Sprintf("%+v", v))
	}
	info.message.WriteString(strings.Join(messages, "; "))
	return createErr(code, info)
}

