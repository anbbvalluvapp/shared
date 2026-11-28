package shared

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"mime/multipart"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

type Header struct {
	Key   string
	Value string
}

func AsHeader(key string, value any) *Header {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil
	}
	return &Header{key, fmt.Sprintf("%v", value)}
}

type Request struct {
	Path           string
	Method         string
	Body           []byte
	Params         map[string][]string
	Files          map[string][]*multipart.FileHeader `json:"-"`
	HydrateDepth   int
	IncludeDeleted bool
}

type Response struct {
	StatusCode int
	Payload    any
	Headers    map[string]string
	Error      error
}

type PagedResult struct {
	Records      any    `json:"records"`
	Page         int    `json:"page"`
	PageSize     int    `json:"page_size"`
	TotalRecords int64  `json:"total_records"`
	TotalPages   int    `json:"total_pages"`
	StartRecord  int64  `json:"start_record"`
	EndRecord    int64  `json:"end_record"`
	HasNext      bool   `json:"has_next"`
	HasPrev      bool   `json:"has_prev"`
	Sort         string `json:"sort"`
}

func NewPagedResult(records any, recordCount int, page int, pageSize int, totalRecords int64, sort string) *PagedResult {
	if pageSize <= 0 {
		pageSize = 20
	}
	if page <= 0 {
		page = 1
	}
	totalPages := 0
	if totalRecords > 0 {
		totalPages = int((totalRecords + int64(pageSize) - 1) / int64(pageSize))
	}

	var startRecord, endRecord int64
	if totalRecords > 0 && recordCount > 0 {
		startRecord = int64((page-1)*pageSize + 1)
		endRecord = startRecord + int64(recordCount) - 1
		if endRecord > totalRecords {
			endRecord = totalRecords
		}
	}

	return &PagedResult{
		Records:      records,
		Page:         page,
		PageSize:     pageSize,
		TotalRecords: totalRecords,
		TotalPages:   totalPages,
		StartRecord:  startRecord,
		EndRecord:    endRecord,
		HasNext:      page < totalPages,
		HasPrev:      page > 1,
		Sort:         sort,
	}
}

func CreateResponse(statusCode int, values ...any) *Response {
	resp := &Response{
		StatusCode: statusCode,
		Headers:    make(map[string]string, 0),
	}

	for _, v := range values {
		switch val := v.(type) {
		case error:
			resp.Error = val
		case *Header:
			if val.Key == "" {
				continue
			}
			resp.Headers[val.Key] = val.Value
		default:
			resp.Payload = val
		}
	}

	return resp
}

// Segment represents a parsed path node with its entity mapping and selector (ID).
type Segment struct {
	EntityName string
	Selector   string
	Table      *Table    `json:"-"`
	Relation   *Relation `json:"-"`
}

// Interceptor provides hooks to customize or inspect pipeline milestones.
type Interceptor interface {
	BeforeParse(ctx context.Context, req *Request) Err
	AfterParse(ctx context.Context, req *Request, segments []Segment) Err
	BeforeExecute(ctx context.Context, req *Request, segments []Segment, payload any) Err
	AfterExecute(ctx context.Context, req *Request, segments []Segment, result any, err Err)
}

// BaseInterceptor provides empty default implementations for Interceptor.
type BaseInterceptor struct{}

func (BaseInterceptor) BeforeParse(ctx context.Context, req *Request) Err {
	return nil
}
func (BaseInterceptor) AfterParse(ctx context.Context, req *Request, segments []Segment) Err {
	return nil
}
func (BaseInterceptor) BeforeExecute(ctx context.Context, req *Request, segments []Segment, payload any) Err {
	return nil
}
func (BaseInterceptor) AfterExecute(ctx context.Context, req *Request, segments []Segment, result any, err Err) {
}

var (
	commonInterceptors []Interceptor
	tenantInterceptors = make(map[string][]Interceptor)
	interceptorsMu     sync.RWMutex
)

// RegisterCommonInterceptor registers a global OOTB interceptor that runs across all tenants.
func RegisterCommonInterceptor(ic Interceptor) {
	interceptorsMu.Lock()
	defer interceptorsMu.Unlock()
	commonInterceptors = append(commonInterceptors, ic)
}

// RegisterTenantInterceptor registers an interceptor for a specific tenant mnemonic.
func RegisterTenantInterceptor(mnemonic string, ic Interceptor) {
	interceptorsMu.Lock()
	defer interceptorsMu.Unlock()
	key := strings.ToLower(strings.TrimSpace(mnemonic))
	tenantInterceptors[key] = append(tenantInterceptors[key], ic)
}

// GetCommonInterceptors returns a snapshot of registered OOTB common interceptors.
func GetCommonInterceptors() []Interceptor {
	interceptorsMu.RLock()
	defer interceptorsMu.RUnlock()
	out := make([]Interceptor, len(commonInterceptors))
	copy(out, commonInterceptors)
	return out
}

// GetTenantInterceptors returns a snapshot of registered interceptors for the given tenant mnemonic.
func GetTenantInterceptors(mnemonic string) []Interceptor {
	interceptorsMu.RLock()
	defer interceptorsMu.RUnlock()
	key := strings.ToLower(strings.TrimSpace(mnemonic))
	tics := tenantInterceptors[key]
	out := make([]Interceptor, len(tics))
	copy(out, tics)
	return out
}

// --- Delegated Logging Bridge ---
// Tenant executables do not own a logging subsystem, log files, or DB connection.
// Instead, log statements emitted via shared.Log(...) inside a tenant process are captured
// and replayed directly into the parent server's (vapps.exe) central logging engine.

type LogLevel string

const (
	LogVerbose LogLevel = "VERBOSE"
	LogDebug   LogLevel = "DEBUG"
	LogDetail  LogLevel = "DETAIL"
	LogInfo    LogLevel = "INFO"
	LogWarning LogLevel = "WARNING"
	LogError   LogLevel = "ERROR"
	LogPerf    LogLevel = "PERF"
	LogFatal   LogLevel = "FATAL"
)

type DelegatedLogEntry struct {
	Level     LogLevel `json:"level"`
	Caller    string   `json:"caller,omitempty"`
	Namespace string   `json:"namespace"`
	Key       string   `json:"key"`
	Message   string   `json:"message"`
}

func captureCaller() string {
	var pcs [16]uintptr
	n := runtime.Callers(2, pcs[:])
	if n == 0 {
		return "__"
	}
	frames := runtime.CallersFrames(pcs[:n])
	for {
		frame, more := frames.Next()
		if !strings.HasSuffix(frame.File, "pipeline_types.go") {
			if frame.File != "" {
				return fmt.Sprintf("%s/%s:%d", filepath.Base(filepath.Dir(frame.File)), filepath.Base(frame.File), frame.Line)
			}
			return "__"
		}
		if !more {
			break
		}
	}
	return "__"
}

type HostLogSink func(ctx context.Context, entry DelegatedLogEntry)

var (
	hostLogSink   HostLogSink
	hostLogSinkMu sync.RWMutex

	tenantResourceBundles   = make(map[string]map[string]map[string]map[string]string)
	tenantResourceBundlesMu sync.RWMutex

	tenantLogLevels   = make(map[string]map[string]LogLevel)
	tenantLogLevelsMu sync.RWMutex

	tenantLogBuffer   []DelegatedLogEntry
	tenantLogBufferMu sync.Mutex

	logLevelSeverity = map[LogLevel]int{
		LogVerbose: -8,
		LogDebug:   -6,
		LogDetail:  -4,
		LogInfo:    0,
		LogWarning: 4,
		LogError:   8,
		LogPerf:    10,
		LogFatal:   12,
	}
)

// RegisterHostLogSink is called by the central server (vapps.exe) so that any logs emitted
// by tenant processes or shared components are routed into the server's logging.Logger.
func RegisterHostLogSink(sink HostLogSink) {
	hostLogSinkMu.Lock()
	defer hostLogSinkMu.Unlock()
	hostLogSink = sink
}

// ParseLogLevel converts a case-insensitive level string into a shared.LogLevel.
func ParseLogLevel(s string) (LogLevel, bool) {
	switch strings.ToUpper(strings.TrimSpace(s)) {
	case "VERBOSE":
		return LogVerbose, true
	case "DEBUG":
		return LogDebug, true
	case "DETAIL":
		return LogDetail, true
	case "INFO":
		return LogInfo, true
	case "WARNING", "WARN":
		return LogWarning, true
	case "ERROR":
		return LogError, true
	case "PERF":
		return LogPerf, true
	case "FATAL":
		return LogFatal, true
	default:
		return LogInfo, false
	}
}

// SetTenantLogLevel configures the minimum log level for a tenant and optional namespace.
// An empty namespace or "root" sets the tenant's default threshold.
func SetTenantLogLevel(mnemonic, namespace string, level LogLevel) {
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	ns := strings.TrimSpace(namespace)
	if ns == "" {
		ns = "root"
	}
	if m == "" {
		return
	}
	tenantLogLevelsMu.Lock()
	defer tenantLogLevelsMu.Unlock()
	if tenantLogLevels[m] == nil {
		tenantLogLevels[m] = make(map[string]LogLevel)
	}
	tenantLogLevels[m][ns] = level
}

// LoadTenantLoggingConfig reads a tenant-local logging.json file (and VAPP_LOG_LEVEL env override)
// to configure log levels independently inside the tenant process.
func LoadTenantLoggingConfig(mnemonic, path string) {
	if envLvl := strings.TrimSpace(os.Getenv("VAPP_LOG_LEVEL")); envLvl != "" {
		if lvl, ok := ParseLogLevel(envLvl); ok {
			SetTenantLogLevel(mnemonic, "root", lvl)
		}
	}
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var cfg struct {
		Levels map[string]string `json:"levels"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return
	}
	for ns, lvlStr := range cfg.Levels {
		if lvl, ok := ParseLogLevel(lvlStr); ok {
			SetTenantLogLevel(mnemonic, ns, lvl)
		}
	}
}

// IsLogLevelEnabled checks whether level meets or exceeds the configured threshold for the tenant/namespace.
func IsLogLevelEnabled(ctx context.Context, namespace string, level LogLevel) bool {
	m, _ := GetTenantMnemonic(ctx)
	m = strings.ToLower(strings.TrimSpace(m))
	effective := LogInfo

	tenantLogLevelsMu.RLock()
	if levels := tenantLogLevels[m]; levels != nil {
		if lvl, ok := levels[namespace]; ok {
			effective = lvl
		} else if lvl, ok := levels["root"]; ok {
			effective = lvl
		}
	}
	tenantLogLevelsMu.RUnlock()

	return logLevelSeverity[level] >= logLevelSeverity[effective]
}

// RegisterTenantLogBundle allows tenant hook processes to register custom namespace message resource bundles
// for the default locale (""). Retained locally inside the tenant process.
func RegisterTenantLogBundle(mnemonic, namespace string, props map[string]string) {
	RegisterTenantLogBundleForLocale(mnemonic, namespace, "", props)
}

// RegisterTenantLogBundleForLocale registers a message resource bundle for a specific locale locally inside the tenant process.
func RegisterTenantLogBundleForLocale(mnemonic, namespace, locale string, props map[string]string) {
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	ns := strings.TrimSpace(namespace)
	loc := strings.TrimSpace(locale)
	if m == "" || ns == "" || len(props) == 0 {
		return
	}

	tenantResourceBundlesMu.Lock()
	if tenantResourceBundles[m] == nil {
		tenantResourceBundles[m] = make(map[string]map[string]map[string]string)
	}
	if tenantResourceBundles[m][ns] == nil {
		tenantResourceBundles[m][ns] = make(map[string]map[string]string)
	}
	tenantResourceBundles[m][ns][loc] = props
	tenantResourceBundlesMu.Unlock()
}

// RegisterTenantResourceFS parses all messages*.properties files in fsys and registers them
// per locale under the specified tenant and namespace.
func RegisterTenantResourceFS(mnemonic, namespace string, fsys fs.FS) error {
	return fs.WalkDir(fsys, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		base := filepath.Base(path)
		if !strings.HasPrefix(base, "messages") || !strings.HasSuffix(base, ".properties") {
			return nil
		}
		locale := ""
		stem := strings.TrimSuffix(base, ".properties")
		if strings.HasPrefix(stem, "messages_") {
			locale = strings.TrimPrefix(stem, "messages_")
		}

		file, oerr := fsys.Open(path)
		if oerr != nil {
			return oerr
		}
		defer file.Close()

		props := make(map[string]string)
		scanner := bufio.NewScanner(file)
		for scanner.Scan() {
			line := strings.TrimSpace(scanner.Text())
			if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, "!") {
				continue
			}
			if idx := strings.IndexAny(line, "=:"); idx != -1 {
				k := strings.TrimSpace(line[:idx])
				v := strings.TrimSpace(line[idx+1:])
				if k != "" {
					props[k] = v
				}
			} else {
				parts := strings.Fields(line)
				if len(parts) >= 2 {
					props[parts[0]] = strings.TrimSpace(line[len(parts[0]):])
				}
			}
		}
		if err := scanner.Err(); err != nil {
			return err
		}
		if len(props) > 0 {
			RegisterTenantLogBundleForLocale(mnemonic, namespace, locale, props)
		}
		return nil
	})
}

// FormatMessage formats a localized string using the tenant's registered resource bundles.
// It inspects ctx for the request locale, resolving in order:
// {namespace}:{locale} -> {namespace}:{base_locale} -> {namespace}: (default)
// If the key is not found in the tenant bundles, it falls back to "/key/ [params]".
func FormatMessage(ctx context.Context, namespace, key string, params ...any) string {
	mnemonic, _ := GetTenantMnemonic(ctx)
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	locale := GetLocale(ctx)

	var candidates []string
	if strings.Contains(locale, "_") {
		candidates = []string{locale, strings.Split(locale, "_")[0], ""}
	} else if locale != "" {
		candidates = []string{locale, ""}
	} else {
		candidates = []string{""}
	}

	tenantResourceBundlesMu.RLock()
	bundles := tenantResourceBundles[m]
	var pattern string
	found := false
	if bundles != nil && bundles[namespace] != nil {
		for _, loc := range candidates {
			if props := bundles[namespace][loc]; props != nil {
				if val, exists := props[key]; exists {
					pattern = val
					found = true
					break
				}
			}
		}
	}
	tenantResourceBundlesMu.RUnlock()

	if !found {
		if len(params) > 0 {
			return fmt.Sprintf("/%s/ %v", key, params)
		}
		return "/" + key + "/"
	}

	if len(params) > 0 {
		return fmt.Sprintf(pattern, params...)
	}
	return pattern
}

type logBufferContextKey struct{}

// requestLogBuffer isolates delegated logs emitted during a single concurrent IPC invocation.
type requestLogBuffer struct {
	mu      sync.Mutex
	entries []DelegatedLogEntry
}

func withRequestLogBuffer(ctx context.Context) (context.Context, *requestLogBuffer) {
	if ctx == nil {
		ctx = context.Background()
	}
	buf := &requestLogBuffer{}
	return context.WithValue(ctx, logBufferContextKey{}, buf), buf
}

func (b *requestLogBuffer) add(entry DelegatedLogEntry) {
	b.mu.Lock()
	b.entries = append(b.entries, entry)
	b.mu.Unlock()
}

func (b *requestLogBuffer) drain() []DelegatedLogEntry {
	b.mu.Lock()
	defer b.mu.Unlock()
	if len(b.entries) == 0 {
		return nil
	}
	out := b.entries
	b.entries = nil
	return out
}

// Log records a log entry. If running inside the central server, it dispatches immediately
// to the host logger. If running inside a tenant hook executable, it checks the tenant's
// local log level, formats the localized message using its own resource bundles, and queues
// the pre-formatted entry to be written directly to the server's logging channels over IPC.
func Log(ctx context.Context, level LogLevel, namespace, key string, params ...any) {
	hostLogSinkMu.RLock()
	sink := hostLogSink
	hostLogSinkMu.RUnlock()

	if sink != nil {
		msg := fmt.Sprint(params...)
		if msg == "" {
			msg = key
		}
		entry := DelegatedLogEntry{
			Level:     level,
			Caller:    captureCaller(),
			Namespace: namespace,
			Key:       key,
			Message:   msg,
		}
		sink(ctx, entry)
		return
	}

	if !IsLogLevelEnabled(ctx, namespace, level) {
		return
	}

	entry := DelegatedLogEntry{
		Level:     level,
		Caller:    captureCaller(),
		Namespace: namespace,
		Key:       key,
		Message:   FormatMessage(ctx, namespace, key, params...),
	}

	if ctx != nil {
		if buf, ok := ctx.Value(logBufferContextKey{}).(*requestLogBuffer); ok && buf != nil {
			buf.add(entry)
			return
		}
	}

	tenantLogBufferMu.Lock()
	tenantLogBuffer = append(tenantLogBuffer, entry)
	tenantLogBufferMu.Unlock()
}

func LogInfoMsg(ctx context.Context, namespace, key string, params ...any) {
	Log(ctx, LogInfo, namespace, key, params...)
}

func LogDebugMsg(ctx context.Context, namespace, key string, params ...any) {
	Log(ctx, LogDebug, namespace, key, params...)
}

func LogWarningMsg(ctx context.Context, namespace, key string, params ...any) {
	Log(ctx, LogWarning, namespace, key, params...)
}

func LogErrorMsg(ctx context.Context, namespace, key string, params ...any) {
	Log(ctx, LogError, namespace, key, params...)
}

func drainTenantLogBuffer() []DelegatedLogEntry {
	tenantLogBufferMu.Lock()
	defer tenantLogBufferMu.Unlock()
	if len(tenantLogBuffer) == 0 {
		return nil
	}
	out := tenantLogBuffer
	tenantLogBuffer = nil
	return out
}

