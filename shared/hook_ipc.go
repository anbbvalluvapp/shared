package shared

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const hookCallTimeout = 10 * time.Second

const (
	milestoneHandshake     = MilestoneHandshake
	milestoneBeforeParse   = MilestoneBeforeParse
	milestoneAfterParse    = MilestoneAfterParse
	milestoneBeforeExecute = MilestoneBeforeExecute
	milestoneAfterExecute  = MilestoneAfterExecute
)

type ipcSegment struct {
	EntityName string `json:"entity_name"`
	Selector   string `json:"selector"`
	SchemaName string `json:"schema_name,omitempty"`
	TableName  string `json:"table_name,omitempty"`
	TypeName   string `json:"type_name,omitempty"`
}

type ipcRequest struct {
	ReqID         uint64          `json:"req_id,omitempty"`
	TimeoutMs     int64           `json:"timeout_ms,omitempty"`
	Milestone     hookMilestone   `json:"milestone"`
	Mnemonic      string          `json:"mnemonic"`
	UserId        string          `json:"user_id,omitempty"`
	Locale        string          `json:"locale,omitempty"`
	Req           *Request        `json:"req,omitempty"`
	Segments      []ipcSegment    `json:"segments,omitempty"`
	EntityKey     string          `json:"entity_key,omitempty"`
	IsSlice       bool            `json:"is_slice,omitempty"`
	Payload       json.RawMessage `json:"payload,omitempty"`
	BeforePayload json.RawMessage `json:"before_payload,omitempty"`
	ExecErr       string          `json:"exec_err,omitempty"`
	ExecCode      string          `json:"exec_code,omitempty"`
}

type ipcResponse struct {
	ReqID       uint64              `json:"req_id,omitempty"`
	GoVersion   string              `json:"go_version,omitempty"`
	GOOS        string              `json:"goos,omitempty"`
	GOARCH      string              `json:"goarch,omitempty"`
	Req         *Request            `json:"req,omitempty"`
	Payload     json.RawMessage     `json:"payload,omitempty"`
	ErrCode     string              `json:"err_code,omitempty"`
	ErrMsg      string              `json:"err_msg,omitempty"`
	Logs        []DelegatedLogEntry `json:"logs,omitempty"`
	EntityHooks []string            `json:"entity_hooks,omitempty"`
}

func extractReqIDBestEffort(raw []byte) uint64 {
	var partial struct {
		ReqID uint64 `json:"req_id"`
	}
	if err := json.Unmarshal(raw, &partial); err == nil {
		return partial.ReqID
	}
	return 0
}

// ServeTenantHooks starts the tenant executable in hook worker mode.
// It connects via Unix Domain Socket (or loopback TCP) if VAPP_IPC_ADDR is set in environment,
// otherwise falling back to standard Stdin/Stdout pipes.
func ServeTenantHooks() {
	var reader io.Reader = os.Stdin
	var writer io.Writer = os.Stdout

	netType := strings.TrimSpace(os.Getenv("VAPP_IPC_NET"))
	addr := strings.TrimSpace(os.Getenv("VAPP_IPC_ADDR"))

	if netType != "" && addr != "" {
		conn, err := net.DialTimeout(netType, addr, 5*time.Second)
		if err == nil {
			defer conn.Close()
			reader = conn
			writer = conn
		} else {
			fmt.Fprintf(os.Stderr, "[TenantHookWorker] Failed to connect to IPC socket %s://%s: %v, falling back to stdio\n", netType, addr, err)
		}
	}

	scanner := bufio.NewScanner(reader)
	// Allow up to 32MB payloads over the IPC channel
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)
	encoder := json.NewEncoder(writer)

	var encodeMu sync.Mutex
	sendResponse := func(resp ipcResponse) {
		encodeMu.Lock()
		_ = encoder.Encode(resp)
		encodeMu.Unlock()
	}

	maxWorkers := runtime.NumCPU() * 2
	if maxWorkers < 4 {
		maxWorkers = 4
	}
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup

	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var ireq ipcRequest
		if err := json.Unmarshal(line, &ireq); err != nil {
			sendResponse(ipcResponse{
				ReqID:   extractReqIDBestEffort(line),
				ErrCode: ErrSystem,
				ErrMsg:  fmt.Sprintf("tenant hook decode error: %v", err),
			})
			continue
		}

		if ireq.Milestone == milestoneHandshake {
			LoadTenantLoggingConfig(ireq.Mnemonic, "logging.json")
			sendResponse(ipcResponse{
				ReqID:       ireq.ReqID,
				GoVersion:   runtime.Version(),
				GOOS:        runtime.GOOS,
				GOARCH:      runtime.GOARCH,
				Logs:        drainTenantLogBuffer(),
				EntityHooks: GetRegisteredEntityKeys(ireq.Mnemonic),
			})
			continue
		}

		wg.Add(1)
		sem <- struct{}{}
		go func(req ipcRequest) {
			defer wg.Done()
			defer func() { <-sem }()

			baseCtx := WithIdentity(context.Background(), req.Mnemonic, req.UserId, req.Locale)
			if req.TimeoutMs > 0 {
				var cancel context.CancelFunc
				baseCtx, cancel = context.WithTimeout(baseCtx, time.Duration(req.TimeoutMs)*time.Millisecond)
				defer cancel()
			}
			reqCtx, reqLogs := withRequestLogBuffer(baseCtx)
			defer func() {
				if r := recover(); r != nil {
					sendResponse(ipcResponse{
						ReqID:   req.ReqID,
						ErrCode: ErrSystem,
						ErrMsg:  fmt.Sprintf("tenant hook panic recovered: %v", r),
						Logs:    reqLogs.drain(),
					})
				}
			}()

			resp := dispatchLocalTenantHook(reqCtx, &req)
			resp.ReqID = req.ReqID
			resp.Logs = reqLogs.drain()
			sendResponse(resp)
		}(ireq)
	}
	wg.Wait()
	if err := scanner.Err(); err != nil {
		fmt.Fprintf(os.Stderr, "[TenantHookWorker] IPC scanner error: %v\n", err)
	}
}

func dispatchLocalTenantHook(ctx context.Context, ireq *ipcRequest) ipcResponse {
	var execErr Err
	if ireq.ExecCode != "" || ireq.ExecErr != "" {
		execErr = AsErr(ireq.ExecCode, ireq.ExecErr)
	}

	// 1. Dispatch Entity Lifecycle Milestones
	switch ireq.Milestone {
	case MilestoneBeforeCreate, MilestoneAfterCreate, MilestoneBeforeDelete, MilestoneAfterDelete:
		payloadInstance := decodeTypedPayload(ireq.EntityKey, ireq.IsSlice, ireq.Payload)
		entityHooksMu.RLock()
		hooks := getLocalHooksLocked(ireq.Mnemonic, ireq.EntityKey)
		entityHooksMu.RUnlock()
		var cerr Err
		for _, h := range hooks {
			switch ireq.Milestone {
			case MilestoneBeforeCreate:
				cerr = h.BeforeCreate(ctx, payloadInstance)
			case MilestoneAfterCreate:
				h.AfterCreate(ctx, payloadInstance, execErr)
			case MilestoneBeforeDelete:
				cerr = h.BeforeDelete(ctx, payloadInstance)
			case MilestoneAfterDelete:
				h.AfterDelete(ctx, payloadInstance, execErr)
			}
			if cerr != nil {
				break
			}
		}
		var mutatedPayload json.RawMessage
		if cerr == nil && payloadInstance != nil && (ireq.Milestone == MilestoneBeforeCreate || ireq.Milestone == MilestoneBeforeDelete) {
			if b, err := json.Marshal(payloadInstance); err == nil {
				mutatedPayload = b
			}
		}
		out := ipcResponse{
			Payload: mutatedPayload,
		}
		if cerr != nil {
			out.ErrCode = cerr.Code()
			out.ErrMsg = cerr.Error()
		}
		return out

	case MilestoneBeforeUpdate, MilestoneAfterUpdate:
		beforeInstance := decodeTypedPayload(ireq.EntityKey, false, ireq.BeforePayload)
		currentInstance := decodeTypedPayload(ireq.EntityKey, false, ireq.Payload)
		entityHooksMu.RLock()
		hooks := getLocalHooksLocked(ireq.Mnemonic, ireq.EntityKey)
		entityHooksMu.RUnlock()
		var cerr Err
		for _, h := range hooks {
			if ireq.Milestone == MilestoneBeforeUpdate {
				cerr = h.BeforeUpdate(ctx, beforeInstance, currentInstance)
				if cerr != nil {
					break
				}
			} else {
				h.AfterUpdate(ctx, beforeInstance, currentInstance, execErr)
			}
		}
		var mutatedPayload json.RawMessage
		if cerr == nil && currentInstance != nil && ireq.Milestone == MilestoneBeforeUpdate {
			if b, err := json.Marshal(currentInstance); err == nil {
				mutatedPayload = b
			}
		}
		out := ipcResponse{
			Payload: mutatedPayload,
		}
		if cerr != nil {
			out.ErrCode = cerr.Code()
			out.ErrMsg = cerr.Error()
		}
		return out
	}

	// 2. Dispatch Pipeline Request Milestones
	ics := GetTenantInterceptors(ireq.Mnemonic)
	if len(ics) == 0 {
		return ipcResponse{}
	}

	segments := make([]Segment, len(ireq.Segments))
	for i, s := range ireq.Segments {
		var tbl *Table
		if s.SchemaName != "" || s.TableName != "" || s.TypeName != "" {
			tbl = &Table{
				SchemaName: s.SchemaName,
				TableName:  s.TableName,
				TypeName:   s.TypeName,
			}
			if rt, ok := ResolveEntityType(s.SchemaName + "." + s.TypeName); ok {
				tbl.Type = rt
			} else if rt, ok := ResolveEntityType(s.TypeName); ok {
				tbl.Type = rt
			}
		}
		segments[i] = Segment{
			EntityName: s.EntityName,
			Selector:   s.Selector,
			Table:      tbl,
		}
	}

	var cerr Err
	var mutatedPayload json.RawMessage

	switch ireq.Milestone {
	case milestoneBeforeParse:
		for _, ic := range ics {
			if cerr = ic.BeforeParse(ctx, ireq.Req); cerr != nil {
				break
			}
		}
	case milestoneAfterParse:
		for _, ic := range ics {
			if cerr = ic.AfterParse(ctx, ireq.Req, segments); cerr != nil {
				break
			}
		}
	case milestoneBeforeExecute:
		payloadInstance := decodeTypedPayload(ireq.EntityKey, ireq.IsSlice, ireq.Payload)
		for _, ic := range ics {
			if cerr = ic.BeforeExecute(ctx, ireq.Req, segments, payloadInstance); cerr != nil {
				break
			}
		}
		if cerr == nil && payloadInstance != nil {
			if b, err := json.Marshal(payloadInstance); err == nil {
				mutatedPayload = b
			}
		}
	case milestoneAfterExecute:
		resultInstance := decodeTypedPayload(ireq.EntityKey, ireq.IsSlice, ireq.Payload)
		var afterExecErr Err
		if ireq.ExecCode != "" || ireq.ExecErr != "" {
			afterExecErr = AsErr(ireq.ExecCode, ireq.ExecErr)
		}
		for _, ic := range ics {
			ic.AfterExecute(ctx, ireq.Req, segments, resultInstance, afterExecErr)
		}
	}

	out := ipcResponse{
		Req:     ireq.Req,
		Payload: mutatedPayload,
	}
	if cerr != nil {
		out.ErrCode = cerr.Code()
		out.ErrMsg = cerr.Error()
	}
	return out
}

func decodeTypedPayload(entityKey string, isSlice bool, raw json.RawMessage) any {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if rt, ok := ResolveEntityType(entityKey); ok && rt != nil {
		if isSlice {
			sliceType := reflect.SliceOf(reflect.PointerTo(rt))
			slicePtr := reflect.New(sliceType)
			if err := json.Unmarshal(raw, slicePtr.Interface()); err == nil {
				return slicePtr.Elem().Interface()
			}
		} else {
			ptr := reflect.New(rt)
			if err := json.Unmarshal(raw, ptr.Interface()); err == nil {
				return ptr.Interface()
			}
		}
	}
	var generic any
	_ = json.Unmarshal(raw, &generic)
	return generic
}

// --- Host-Side Tenant Process Manager (runs in vapps.exe) ---

type tenantWorkerProxy struct {
	mnemonic      string
	exePath       string
	lifecycleMu   sync.Mutex
	transport     *workerTransport
	nextGen       atomic.Uint64
	loadedModTime time.Time
	loadedSize    int64

	hooksMu               sync.RWMutex
	registeredEntityHooks map[string]bool
}

type workerTransport struct {
	generation uint64
	mnemonic   string
	cmd        *exec.Cmd
	listener   net.Listener
	conn       net.Conn
	netType    string
	sockPath   string

	nextReqID atomic.Uint64
	writeMu   sync.Mutex

	pendingMu sync.Mutex
	pending   map[uint64]chan ipcResponse
	closed    bool
	closeErr  error
	closedCh  chan struct{}
	closeOnce sync.Once
}

var (
	tenantLoadState      = make(map[string]bool)
	tenantLoadStateMu    sync.Mutex
	tenantProxies        = make(map[string]*tenantWorkerProxy)
	tenantProxiesMu      sync.RWMutex
	hookReloaderOnce     sync.Once
	hookReloaderStopCh   = make(chan struct{})
	hookReloaderStopOnce sync.Once
)

func resolveHookReloadInterval() time.Duration {
	raw := strings.TrimSpace(os.Getenv("VAPP_HOOK_RELOAD_INTERVAL_MINUTES"))
	if raw == "" {
		return 10 * time.Minute
	}
	mins, err := strconv.Atoi(raw)
	if err != nil {
		return 10 * time.Minute
	}
	if mins < 0 {
		return 0
	}
	if mins == 0 || mins > 10 {
		return 10 * time.Minute
	}
	return time.Duration(mins) * time.Minute
}

func startTenantHookReloader() {
	interval := resolveHookReloadInterval()
	if interval <= 0 {
		return
	}
	hookReloaderOnce.Do(func() {
		go func() {
			ticker := time.NewTicker(interval)
			defer ticker.Stop()
			for {
				select {
				case <-hookReloaderStopCh:
					return
				case <-ticker.C:
					runHookReloadPass()
				}
			}
		}()
	})
}

func runHookReloadPass() {
	tenantProxiesMu.RLock()
	proxies := make([]*tenantWorkerProxy, 0, len(tenantProxies))
	for _, p := range tenantProxies {
		proxies = append(proxies, p)
	}
	tenantProxiesMu.RUnlock()

	for _, p := range proxies {
		p.reloadIfChanged(context.Background())
	}

	// Re-check any tenant keys previously cached as missing so newly published binaries load without server restart.
	tenantLoadStateMu.Lock()
	var pendingKeys []string
	for k := range tenantLoadState {
		tenantProxiesMu.RLock()
		_, hasProxy := tenantProxies[k]
		tenantProxiesMu.RUnlock()
		if !hasProxy {
			delete(tenantLoadState, k)
			pendingKeys = append(pendingKeys, k)
		}
	}
	tenantLoadStateMu.Unlock()

	for _, k := range pendingKeys {
		EnsureTenantHooksLoaded(context.Background(), k)
	}
}

func getTenantWorkerProxy(mnemonic string) *tenantWorkerProxy {
	tenantProxiesMu.RLock()
	defer tenantProxiesMu.RUnlock()
	return tenantProxies[strings.ToLower(strings.TrimSpace(mnemonic))]
}

// ShutdownTenantHooks terminates the background hook reloader and all active tenant worker IPC transports.
func ShutdownTenantHooks() {
	hookReloaderStopOnce.Do(func() {
		close(hookReloaderStopCh)
	})

	tenantProxiesMu.RLock()
	proxies := make([]*tenantWorkerProxy, 0, len(tenantProxies))
	for _, p := range tenantProxies {
		proxies = append(proxies, p)
	}
	tenantProxiesMu.RUnlock()

	for _, p := range proxies {
		p.lifecycleMu.Lock()
		t := p.transport
		p.transport = nil
		p.lifecycleMu.Unlock()
		if t != nil {
			t.shutdown(fmt.Errorf("server shutdown"))
		}
	}
}

// EnsureTenantHooksLoaded checks once per tenant mnemonic if a tenant-specific executable
// exists at $VAPP_TENANT_DIR/<mnemonic>/<mnemonic>.<os>.<arch> (or <mnemonic>[.exe]). If found, it
// launches the worker process, verifies Go version/platform compatibility, and registers a proxy Interceptor.
func EnsureTenantHooksLoaded(ctx context.Context, mnemonic string) {
	key := strings.ToLower(strings.TrimSpace(mnemonic))
	if key == "" {
		return
	}

	startTenantHookReloader()

	tenantLoadStateMu.Lock()
	if tenantLoadState[key] {
		tenantLoadStateMu.Unlock()
		return
	}
	tenantLoadState[key] = true
	tenantLoadStateMu.Unlock()

	clearLoadState := func() {
		tenantLoadStateMu.Lock()
		delete(tenantLoadState, key)
		tenantLoadStateMu.Unlock()
	}

	exePath, err := resolveTenantExecutablePath(key)
	if exePath == "" {
		if err != nil {
			clearLoadState()
			LogErrorMsg(ctx, "base", "tenant.hook.load_failed", fmt.Sprintf("tenant=%s err=%v", key, err))
		}
		return
	}

	proxy := &tenantWorkerProxy{
		mnemonic: key,
		exePath:  exePath,
	}
	if err := proxy.startAndVerify(ctx); err != nil {
		clearLoadState()
		LogErrorMsg(ctx, "base", "tenant.hook.load_failed", fmt.Sprintf("tenant=%s path=%s err=%v", key, exePath, err))
		return
	}

	RegisterTenantInterceptor(key, proxy)
	tenantProxiesMu.Lock()
	tenantProxies[key] = proxy
	tenantProxiesMu.Unlock()
	LogInfoMsg(ctx, "base", "tenant.hook.loaded", fmt.Sprintf("Registered tenant hook executable for [%s] from %s", key, exePath))
}

func resolveTenantExecutablePath(mnemonic string) (string, Err) {
	mnemonic = strings.ToLower(strings.TrimSpace(mnemonic))
	if mnemonic == "" {
		return "", nil
	}
	tenantRoot := strings.TrimSpace(os.Getenv("VAPP_TENANT_DIR"))
	if tenantRoot == "" {
		return "", AsErr(ErrMissingEnviron, "VAPP_TENANT_DIR not defined")
	}

	candidates := []string{
		fmt.Sprintf("%s.%s.%s", mnemonic, runtime.GOOS, runtime.GOARCH),
	}
	if runtime.GOOS == "windows" {
		candidates = append([]string{candidates[0] + ".exe", mnemonic + ".exe"}, candidates...)
	} else {
		candidates = append(candidates, mnemonic)
	}

	for _, binName := range candidates {
		candidate := filepath.Join(tenantRoot, mnemonic, binName)
		if abs, absErr := filepath.Abs(candidate); absErr == nil {
			candidate = abs
		}
		fi, err := os.Stat(candidate)
		if err != nil {
			if os.IsNotExist(err) {
				continue
			}
			return "", AsErr(ErrSystem, fmt.Sprintf("tenant=%s path=%s", mnemonic, candidate), err)
		}
		if fi.IsDir() {
			return "", AsErr(ErrSystem, fmt.Sprintf("tenant=%s hook path %s is a directory", mnemonic, candidate))
		}
		return candidate, nil
	}
	return "", nil
}

func (p *tenantWorkerProxy) startAndVerify(ctx context.Context) error {
	p.lifecycleMu.Lock()
	defer p.lifecycleMu.Unlock()
	if p.transport != nil && !p.transport.isClosed() {
		return nil
	}
	_, err := p.startTransportLocked(ctx)
	return err
}

func (p *tenantWorkerProxy) ensureTransport(ctx context.Context) (*workerTransport, error) {
	p.lifecycleMu.Lock()
	defer p.lifecycleMu.Unlock()
	if ctx != nil && ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if p.transport != nil && !p.transport.isClosed() {
		return p.transport, nil
	}
	return p.startTransportLocked(ctx)
}

func (p *tenantWorkerProxy) clearTransportIfMatch(t *workerTransport) {
	if t == nil {
		return
	}
	p.lifecycleMu.Lock()
	if p.transport == t {
		p.transport = nil
	}
	p.lifecycleMu.Unlock()
}

func (p *tenantWorkerProxy) startTransportLocked(ctx context.Context) (*workerTransport, error) {
	oldTransport := p.transport
	p.transport = nil
	if oldTransport != nil {
		oldTransport.shutdown(fmt.Errorf("restarting tenant worker [%s]", p.mnemonic))
	}

	t, hooks, scanner, modTime, size, err := p.startCandidateTransport(ctx, p.exePath)
	if err != nil {
		return nil, err
	}
	p.hooksMu.Lock()
	p.registeredEntityHooks = hooks
	p.hooksMu.Unlock()
	p.loadedModTime = modTime
	p.loadedSize = size
	p.transport = t
	go t.readLoop(p, scanner)
	return t, nil
}

func (p *tenantWorkerProxy) reloadIfChanged(ctx context.Context) {
	p.lifecycleMu.Lock()
	defer p.lifecycleMu.Unlock()

	exePath := p.exePath
	if resolved, rErr := resolveTenantExecutablePath(p.mnemonic); rErr == nil && resolved != "" {
		exePath = resolved
	}
	fi, err := os.Stat(exePath)
	if err != nil {
		return
	}
	if exePath == p.exePath && !p.loadedModTime.IsZero() && fi.ModTime().Equal(p.loadedModTime) && fi.Size() == p.loadedSize {
		return
	}

	t, hooks, scanner, modTime, size, err := p.startCandidateTransport(ctx, exePath)
	if err != nil {
		LogErrorMsg(ctx, "base", "tenant.hook.reload_failed", fmt.Sprintf("tenant=%s path=%s err=%v", p.mnemonic, exePath, err))
		return
	}

	oldTransport := p.transport
	p.exePath = exePath
	p.hooksMu.Lock()
	p.registeredEntityHooks = hooks
	p.hooksMu.Unlock()
	p.loadedModTime = modTime
	p.loadedSize = size
	p.transport = t
	go t.readLoop(p, scanner)

	LogInfoMsg(ctx, "base", "tenant.hook.reloaded", fmt.Sprintf("Hot-reloaded tenant hook executable for [%s] from %s", p.mnemonic, exePath))
	if oldTransport != nil {
		go oldTransport.drainAndShutdown(fmt.Errorf("tenant hook [%s] hot-reloaded", p.mnemonic), hookCallTimeout)
	}
}

func (p *tenantWorkerProxy) startCandidateTransport(ctx context.Context, exePath string) (*workerTransport, map[string]bool, *bufio.Scanner, time.Time, int64, error) {
	fi, statErr := os.Stat(exePath)
	if statErr != nil {
		return nil, nil, nil, time.Time{}, 0, statErr
	}

	cmd := exec.Command(exePath)
	cmd.Dir = filepath.Dir(exePath)
	// Security boundary: do NOT leak server DB credentials or JWT signing keys to tenant process environment
	cmd.Env = []string{
		"PATH=" + os.Getenv("PATH"),
		"SYSTEMROOT=" + os.Getenv("SYSTEMROOT"),
		"HOME=" + os.Getenv("HOME"),
		"TEMP=" + os.Getenv("TEMP"),
		"TMP=" + os.Getenv("TMP"),
	}
	cmd.Stderr = os.Stderr

	gen := p.nextGen.Add(1)
	// Setup native Unix Domain Socket (or loopback TCP fallback on Windows if unix socket not supported)
	network := "unix"
	sockPath := filepath.Join(os.TempDir(), fmt.Sprintf("vapp_ipc_%s_%d_%d.sock", p.mnemonic, os.Getpid(), gen))
	_ = os.Remove(sockPath)
	ln, err := net.Listen(network, sockPath)
	if err != nil {
		network = "tcp"
		ln, err = net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			return nil, nil, nil, time.Time{}, 0, fmt.Errorf("failed to create IPC listener: %w", err)
		}
		sockPath = ln.Addr().String()
	}

	t := &workerTransport{
		generation: gen,
		mnemonic:   p.mnemonic,
		cmd:        cmd,
		listener:   ln,
		netType:    network,
		sockPath:   sockPath,
		pending:    make(map[uint64]chan ipcResponse),
		closedCh:   make(chan struct{}),
	}

	cmd.Env = append(cmd.Env,
		"VAPP_IPC_NET="+network,
		"VAPP_IPC_ADDR="+sockPath,
	)
	if lvl := os.Getenv("VAPP_LOG_LEVEL"); lvl != "" {
		cmd.Env = append(cmd.Env, "VAPP_LOG_LEVEL="+lvl)
	}

	if err := cmd.Start(); err != nil {
		t.shutdown(err)
		return nil, nil, nil, time.Time{}, 0, err
	}

	// Wait for tenant worker to dial the IPC socket
	type acceptResult struct {
		conn net.Conn
		err  error
	}
	accChan := make(chan acceptResult, 1)
	go func() {
		conn, aerr := ln.Accept()
		accChan <- acceptResult{conn: conn, err: aerr}
	}()

	acceptTimer := time.NewTimer(hookCallTimeout)
	defer acceptTimer.Stop()

	var doneCh <-chan struct{}
	if ctx != nil {
		doneCh = ctx.Done()
	}

	var conn net.Conn
	select {
	case res := <-accChan:
		if res.err != nil {
			t.shutdown(res.err)
			return nil, nil, nil, time.Time{}, 0, fmt.Errorf("failed to accept IPC connection from [%s]: %w", p.mnemonic, res.err)
		}
		conn = res.conn
	case <-doneCh:
		t.shutdown(ctx.Err())
		return nil, nil, nil, time.Time{}, 0, ctx.Err()
	case <-acceptTimer.C:
		err := fmt.Errorf("timeout waiting for tenant worker [%s] to connect to IPC socket", p.mnemonic)
		t.shutdown(err)
		return nil, nil, nil, time.Time{}, 0, err
	}

	t.conn = conn
	scanner := bufio.NewScanner(conn)
	scanner.Buffer(make([]byte, 64*1024), 32*1024*1024)

	// Synchronous handshake before publishing transport for concurrent multiplexed traffic.
	hresp, cerr := performSyncHandshake(ctx, t, scanner, ipcRequest{
		ReqID:     t.nextReqID.Add(1),
		Milestone: milestoneHandshake,
		Mnemonic:  p.mnemonic,
	})
	if cerr != nil {
		t.shutdown(cerr)
		return nil, nil, nil, time.Time{}, 0, cerr
	}
	if hresp.GoVersion != runtime.Version() || hresp.GOOS != runtime.GOOS || hresp.GOARCH != runtime.GOARCH {
		err := fmt.Errorf("ABI/environment mismatch: host=(%s %s/%s) vs tenant=(%s %s/%s)",
			runtime.Version(), runtime.GOOS, runtime.GOARCH,
			hresp.GoVersion, hresp.GOOS, hresp.GOARCH)
		t.shutdown(err)
		return nil, nil, nil, time.Time{}, 0, err
	}

	hooks := make(map[string]bool, len(hresp.EntityHooks))
	for _, k := range hresp.EntityHooks {
		hooks[cleanEntityKey(k)] = true
	}

	return t, hooks, scanner, fi.ModTime(), fi.Size(), nil
}

func performSyncHandshake(ctx context.Context, t *workerTransport, scanner *bufio.Scanner, hreq ipcRequest) (ipcResponse, Err) {
	timeout, err := resolveCallTimeout(ctx)
	if err != nil {
		return ipcResponse{}, AsErr(ErrSystem, err)
	}
	data, merr := json.Marshal(hreq)
	if merr != nil {
		return ipcResponse{}, AsErr(ErrSystem, merr)
	}
	data = append(data, '\n')

	_ = t.conn.SetDeadline(time.Now().Add(timeout))
	defer func() {
		_ = t.conn.SetDeadline(time.Time{})
	}()

	if _, wErr := t.conn.Write(data); wErr != nil {
		return ipcResponse{}, AsErr(ErrSystem, wErr)
	}
	if !scanner.Scan() {
		if sErr := scanner.Err(); sErr != nil {
			return ipcResponse{}, AsErr(ErrSystem, sErr)
		}
		return ipcResponse{}, AsErr(ErrSystem, fmt.Sprintf("tenant worker [%s] closed connection during handshake", t.mnemonic))
	}
	var hresp ipcResponse
	if uErr := json.Unmarshal(scanner.Bytes(), &hresp); uErr != nil {
		return ipcResponse{}, AsErr(ErrSystem, uErr)
	}
	replayDelegatedLogs(ctx, hresp.Logs)
	if hresp.ErrCode != "" || hresp.ErrMsg != "" {
		code := hresp.ErrCode
		if code == "" {
			code = ErrUser
		}
		return hresp, AsErr(code, hresp.ErrMsg)
	}
	return hresp, nil
}

func (p *tenantWorkerProxy) HasEntityHook(entityKey string) bool {
	p.hooksMu.RLock()
	defer p.hooksMu.RUnlock()
	if len(p.registeredEntityHooks) == 0 {
		return false
	}
	cleanKey := cleanEntityKey(entityKey)
	if p.registeredEntityHooks[cleanKey] {
		return true
	}
	if idx := strings.Index(cleanKey, "."); idx != -1 {
		return p.registeredEntityHooks[cleanKey[idx+1:]]
	}
	return false
}

func (p *tenantWorkerProxy) DispatchEntityHook(ctx context.Context, milestone hookMilestone, entityKey string, before any, current any) Err {
	return p.dispatchEntityHook(ctx, milestone, entityKey, before, current, nil)
}

func (p *tenantWorkerProxy) DispatchAfterEntityHook(ctx context.Context, milestone hookMilestone, entityKey string, before any, current any, execErr Err) {
	_ = p.dispatchEntityHook(ctx, milestone, entityKey, before, current, execErr)
}

func (p *tenantWorkerProxy) dispatchEntityHook(ctx context.Context, milestone hookMilestone, entityKey string, before any, current any, execErr Err) Err {
	uid, _ := GetUserId(ctx)
	var rawPayload, rawBefore json.RawMessage
	if current != nil {
		if b, err := json.Marshal(current); err == nil {
			rawPayload = b
		}
	}
	if before != nil {
		if b, err := json.Marshal(before); err == nil {
			rawBefore = b
		}
	}
	var errCode, errMsg string
	if execErr != nil {
		errCode = execErr.Code()
		errMsg = execErr.Error()
	}
	iresp, cerr := p.roundTrip(ctx, ipcRequest{
		Milestone:     milestone,
		Mnemonic:      p.mnemonic,
		UserId:        uid,
		Locale:        GetLocale(ctx),
		EntityKey:     entityKey,
		Payload:       rawPayload,
		BeforePayload: rawBefore,
		ExecCode:      errCode,
		ExecErr:       errMsg,
	})
	if cerr != nil {
		return cerr
	}
	isBefore := milestone == MilestoneBeforeCreate || milestone == MilestoneBeforeUpdate || milestone == MilestoneBeforeDelete
	if isBefore && current != nil && len(iresp.Payload) > 0 && string(iresp.Payload) != "null" {
		_ = json.Unmarshal(iresp.Payload, current)
	}
	return nil
}

func (t *workerTransport) isClosed() bool {
	select {
	case <-t.closedCh:
		return true
	default:
		return false
	}
}

func (t *workerTransport) failureReasonLocked() string {
	if t.closeErr != nil {
		return t.closeErr.Error()
	}
	return fmt.Sprintf("tenant worker [%s] closed connection unexpectedly", t.mnemonic)
}

func (t *workerTransport) failureReason() string {
	t.pendingMu.Lock()
	defer t.pendingMu.Unlock()
	return t.failureReasonLocked()
}

func (t *workerTransport) removePending(reqID uint64) {
	t.pendingMu.Lock()
	delete(t.pending, reqID)
	t.pendingMu.Unlock()
}

func (t *workerTransport) drainAndShutdown(cause error, maxWait time.Duration) {
	deadline := time.Now().Add(maxWait)
	for time.Now().Before(deadline) {
		t.pendingMu.Lock()
		n := len(t.pending)
		t.pendingMu.Unlock()
		if n == 0 {
			break
		}
		time.Sleep(25 * time.Millisecond)
	}
	t.shutdown(cause)
}

func (t *workerTransport) shutdown(cause error) {
	t.closeOnce.Do(func() {
		t.pendingMu.Lock()
		t.closeErr = cause
		t.closed = true
		for id, ch := range t.pending {
			close(ch)
			delete(t.pending, id)
		}
		t.pendingMu.Unlock()
		close(t.closedCh)

		if t.conn != nil {
			_ = t.conn.Close()
		}
		if t.listener != nil {
			_ = t.listener.Close()
		}
		if t.sockPath != "" && t.netType == "unix" {
			_ = os.Remove(t.sockPath)
		}
		if t.cmd != nil && t.cmd.Process != nil {
			_ = t.cmd.Process.Kill()
			_ = t.cmd.Wait()
		}
	})
}

func (t *workerTransport) readLoop(p *tenantWorkerProxy, scanner *bufio.Scanner) {
	var readErr error
	for scanner.Scan() {
		line := scanner.Bytes()
		if len(line) == 0 {
			continue
		}
		var iresp ipcResponse
		if err := json.Unmarshal(line, &iresp); err != nil {
			readErr = fmt.Errorf("tenant worker [%s] invalid IPC frame: %w", p.mnemonic, err)
			break
		}
		t.pendingMu.Lock()
		ch := t.pending[iresp.ReqID]
		delete(t.pending, iresp.ReqID)
		t.pendingMu.Unlock()
		if ch != nil {
			ch <- iresp
			close(ch)
		}
	}
	if readErr == nil {
		if err := scanner.Err(); err != nil {
			readErr = err
		} else {
			readErr = fmt.Errorf("tenant worker [%s] closed connection unexpectedly", p.mnemonic)
		}
	}
	t.shutdown(readErr)
	p.clearTransportIfMatch(t)
}

func resolveCallTimeout(ctx context.Context) (time.Duration, error) {
	if ctx != nil {
		if err := ctx.Err(); err != nil {
			return 0, err
		}
		if deadline, ok := ctx.Deadline(); ok {
			rem := time.Until(deadline)
			if rem <= 0 {
				return 0, context.DeadlineExceeded
			}
			if rem < hookCallTimeout {
				return rem, nil
			}
		}
	}
	return hookCallTimeout, nil
}

func replayDelegatedLogs(ctx context.Context, logs []DelegatedLogEntry) {
	if len(logs) == 0 {
		return
	}
	if ctx == nil {
		ctx = context.Background()
	}
	hostLogSinkMu.RLock()
	sink := hostLogSink
	hostLogSinkMu.RUnlock()
	if sink != nil {
		for _, entry := range logs {
			sink(ctx, entry)
		}
	}
}

func (t *workerTransport) call(ctx context.Context, ireq ipcRequest) (ipcResponse, bool, Err) {
	timeout, err := resolveCallTimeout(ctx)
	if err != nil {
		return ipcResponse{}, false, AsErr(ErrSystem, err)
	}

	reqID := t.nextReqID.Add(1)
	ireq.ReqID = reqID
	if ms := timeout.Milliseconds(); ms > 0 {
		ireq.TimeoutMs = ms
	} else {
		ireq.TimeoutMs = 1
	}

	data, err := json.Marshal(ireq)
	if err != nil {
		return ipcResponse{}, false, AsErr(ErrSystem, err)
	}
	data = append(data, '\n')

	respCh := make(chan ipcResponse, 1)
	t.pendingMu.Lock()
	if t.closed {
		reason := t.failureReasonLocked()
		t.pendingMu.Unlock()
		return ipcResponse{}, true, AsErr(ErrSystem, reason)
	}
	t.pending[reqID] = respCh
	t.pendingMu.Unlock()

	t.writeMu.Lock()
	if ctx != nil && ctx.Err() != nil {
		t.writeMu.Unlock()
		t.removePending(reqID)
		return ipcResponse{}, false, AsErr(ErrSystem, ctx.Err())
	}
	if t.isClosed() {
		t.writeMu.Unlock()
		t.removePending(reqID)
		return ipcResponse{}, true, AsErr(ErrSystem, t.failureReason())
	}
	_ = t.conn.SetWriteDeadline(time.Now().Add(hookCallTimeout))
	_, wErr := t.conn.Write(data)
	_ = t.conn.SetWriteDeadline(time.Time{})
	t.writeMu.Unlock()

	if wErr != nil {
		t.removePending(reqID)
		t.shutdown(wErr)
		return ipcResponse{}, true, AsErr(ErrSystem, wErr)
	}

	timer := time.NewTimer(timeout)
	defer timer.Stop()

	var doneCh <-chan struct{}
	if ctx != nil {
		doneCh = ctx.Done()
	}

	select {
	case iresp, ok := <-respCh:
		if !ok {
			return ipcResponse{}, true, AsErr(ErrSystem, t.failureReason())
		}
		return iresp, false, nil
	case <-t.closedCh:
		t.removePending(reqID)
		select {
		case iresp, ok := <-respCh:
			if ok {
				return iresp, false, nil
			}
		default:
		}
		return ipcResponse{}, true, AsErr(ErrSystem, t.failureReason())
	case <-doneCh:
		// Per-request cancellation must never terminate shared IPC transport or sibling requests.
		t.removePending(reqID)
		return ipcResponse{}, false, AsErr(ErrSystem, ctx.Err())
	case <-timer.C:
		// Per-request timeout must never terminate shared IPC transport or sibling requests.
		t.removePending(reqID)
		return ipcResponse{}, false, AsErr(ErrSystem, fmt.Sprintf("tenant worker [%s] timed out after %v", t.mnemonic, timeout))
	}
}

func (p *tenantWorkerProxy) roundTrip(ctx context.Context, ireq ipcRequest) (ipcResponse, Err) {
	if ctx != nil && ctx.Err() != nil {
		return ipcResponse{}, AsErr(ErrSystem, ctx.Err())
	}

	t, err := p.ensureTransport(ctx)
	if err != nil {
		return ipcResponse{}, AsErr(ErrSystem, fmt.Sprintf("tenant worker [%s] unavailable: %v", p.mnemonic, err))
	}

	iresp, transportDead, cerr := t.call(ctx, ireq)
	if transportDead && (ctx == nil || ctx.Err() == nil) {
		p.clearTransportIfMatch(t)
		if t2, err2 := p.ensureTransport(ctx); err2 == nil {
			iresp, _, cerr = t2.call(ctx, ireq)
		} else {
			return ipcResponse{}, AsErr(ErrSystem, fmt.Sprintf("tenant worker [%s] unavailable: %v", p.mnemonic, err2))
		}
	}
	if cerr != nil {
		return iresp, cerr
	}

	replayDelegatedLogs(ctx, iresp.Logs)
	if iresp.ErrCode != "" || iresp.ErrMsg != "" {
		code := iresp.ErrCode
		if code == "" {
			code = ErrUser
		}
		return iresp, AsErr(code, iresp.ErrMsg)
	}
	return iresp, nil
}

func toIPCSegments(segments []Segment) ([]ipcSegment, string) {
	out := make([]ipcSegment, len(segments))
	var leafEntityKey string
	for i, s := range segments {
		iseg := ipcSegment{
			EntityName: s.EntityName,
			Selector:   s.Selector,
		}
		if s.Table != nil {
			iseg.SchemaName = s.Table.SchemaName
			iseg.TableName = s.Table.TableName
			iseg.TypeName = s.Table.TypeName
		}
		out[i] = iseg
	}
	if len(out) > 0 {
		last := out[len(out)-1]
		if last.SchemaName != "" && last.TypeName != "" {
			leafEntityKey = last.SchemaName + "." + last.TypeName
		} else if last.TypeName != "" {
			leafEntityKey = last.TypeName
		} else {
			leafEntityKey = last.EntityName
		}
	}
	return out, leafEntityKey
}

func (p *tenantWorkerProxy) BeforeParse(ctx context.Context, req *Request) Err {
	uid, _ := GetUserId(ctx)
	iresp, cerr := p.roundTrip(ctx, ipcRequest{
		Milestone: milestoneBeforeParse,
		Mnemonic:  p.mnemonic,
		UserId:    uid,
		Locale:    GetLocale(ctx),
		Req:       req,
	})
	if cerr != nil {
		return cerr
	}
	if iresp.Req != nil && req != nil {
		*req = *iresp.Req
	}
	return nil
}

func (p *tenantWorkerProxy) AfterParse(ctx context.Context, req *Request, segments []Segment) Err {
	uid, _ := GetUserId(ctx)
	isegs, leafKey := toIPCSegments(segments)
	iresp, cerr := p.roundTrip(ctx, ipcRequest{
		Milestone: milestoneAfterParse,
		Mnemonic:  p.mnemonic,
		UserId:    uid,
		Locale:    GetLocale(ctx),
		Req:       req,
		Segments:  isegs,
		EntityKey: leafKey,
	})
	if cerr != nil {
		return cerr
	}
	if iresp.Req != nil && req != nil {
		*req = *iresp.Req
	}
	return nil
}

func (p *tenantWorkerProxy) BeforeExecute(ctx context.Context, req *Request, segments []Segment, payload any) Err {
	uid, _ := GetUserId(ctx)
	isegs, leafKey := toIPCSegments(segments)
	var rawPayload json.RawMessage
	isSlice := false
	if payload != nil {
		rv := reflect.ValueOf(payload)
		isSlice = rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array
		if b, err := json.Marshal(payload); err == nil {
			rawPayload = b
		}
	}
	iresp, cerr := p.roundTrip(ctx, ipcRequest{
		Milestone: milestoneBeforeExecute,
		Mnemonic:  p.mnemonic,
		UserId:    uid,
		Locale:    GetLocale(ctx),
		Req:       req,
		Segments:  isegs,
		EntityKey: leafKey,
		IsSlice:   isSlice,
		Payload:   rawPayload,
	})
	if cerr != nil {
		return cerr
	}
	if iresp.Req != nil && req != nil {
		*req = *iresp.Req
	}
	if payload != nil && len(iresp.Payload) > 0 && string(iresp.Payload) != "null" {
		rv := reflect.ValueOf(payload)
		if rv.Kind() == reflect.Pointer {
			_ = json.Unmarshal(iresp.Payload, payload)
		} else if rv.Kind() == reflect.Slice {
			slicePtr := reflect.New(rv.Type())
			slicePtr.Elem().Set(rv)
			if err := json.Unmarshal(iresp.Payload, slicePtr.Interface()); err == nil {
				// Copy mutated elements in place if lengths match
				newSlice := slicePtr.Elem()
				for i := 0; i < rv.Len() && i < newSlice.Len(); i++ {
					rv.Index(i).Set(newSlice.Index(i))
				}
			}
		}
	}
	return nil
}

func (p *tenantWorkerProxy) AfterExecute(ctx context.Context, req *Request, segments []Segment, result any, err Err) {
	uid, _ := GetUserId(ctx)
	isegs, leafKey := toIPCSegments(segments)
	var rawResult json.RawMessage
	isSlice := false
	if result != nil {
		rv := reflect.ValueOf(result)
		isSlice = rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array
		if b, mErr := json.Marshal(result); mErr == nil {
			rawResult = b
		}
	}
	var errCode, errMsg string
	if err != nil {
		errCode = err.Code()
		errMsg = err.Error()
	}
	_, _ = p.roundTrip(ctx, ipcRequest{
		Milestone: milestoneAfterExecute,
		Mnemonic:  p.mnemonic,
		UserId:    uid,
		Locale:    GetLocale(ctx),
		Req:       req,
		Segments:  isegs,
		EntityKey: leafKey,
		IsSlice:   isSlice,
		Payload:   rawResult,
		ExecCode:  errCode,
		ExecErr:   errMsg,
	})
}
