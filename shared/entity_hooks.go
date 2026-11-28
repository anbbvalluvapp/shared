package shared

import (
	"context"
	"reflect"
	"strings"
	"sync"
)

// HookMilestone identifies the lifecycle phase of an entity or request.
type HookMilestone string
type hookMilestone = HookMilestone

const (
	MilestoneHandshake     hookMilestone = "Handshake"
	MilestoneBeforeParse   hookMilestone = "BeforeParse"
	MilestoneAfterParse    hookMilestone = "AfterParse"
	MilestoneBeforeExecute hookMilestone = "BeforeExecute"
	MilestoneAfterExecute  hookMilestone = "AfterExecute"

	MilestoneBeforeCreate  hookMilestone = "BeforeCreate"
	MilestoneAfterCreate   hookMilestone = "AfterCreate"
	MilestoneBeforeUpdate  hookMilestone = "BeforeUpdate"
	MilestoneAfterUpdate   hookMilestone = "AfterUpdate"
	MilestoneBeforeDelete  hookMilestone = "BeforeDelete"
	MilestoneAfterDelete   hookMilestone = "AfterDelete"
)

// EntityHook is the untyped / reflection-friendly interface for entity lifecycle events.
// Handlers can inspect or modify 'current' (and compare against 'before' on updates/deletes).
// Returning a non-nil Err from Before* aborts the transaction and rolls back all changes;
// After* hooks run after commit or rollback and receive execErr (nil on commit, non-nil on failure/rollback).
type EntityHook interface {
	BeforeCreate(ctx context.Context, entity any) Err
	AfterCreate(ctx context.Context, entity any, err Err)
	BeforeUpdate(ctx context.Context, before any, current any) Err
	AfterUpdate(ctx context.Context, before any, current any, err Err)
	BeforeDelete(ctx context.Context, entity any) Err
	AfterDelete(ctx context.Context, entity any, err Err)
}

// BaseEntityHook provides no-op default implementations so developers only override
// the specific lifecycle event(s) their domain rule requires.
type BaseEntityHook struct{}

func (BaseEntityHook) BeforeCreate(ctx context.Context, entity any) Err                 { return nil }
func (BaseEntityHook) AfterCreate(ctx context.Context, entity any, err Err)              {}
func (BaseEntityHook) BeforeUpdate(ctx context.Context, before any, current any) Err     { return nil }
func (BaseEntityHook) AfterUpdate(ctx context.Context, before any, current any, err Err) {}
func (BaseEntityHook) BeforeDelete(ctx context.Context, entity any) Err                 { return nil }
func (BaseEntityHook) AfterDelete(ctx context.Context, entity any, err Err)              {}

// TypedEntityHook provides strongly-typed lifecycle methods for a specific domain struct *T.
type TypedEntityHook[T any] interface {
	BeforeCreate(ctx context.Context, entity *T) Err
	AfterCreate(ctx context.Context, entity *T, err Err)
	BeforeUpdate(ctx context.Context, before *T, current *T) Err
	AfterUpdate(ctx context.Context, before *T, current *T, err Err)
	BeforeDelete(ctx context.Context, entity *T) Err
	AfterDelete(ctx context.Context, entity *T, err Err)
}

// BaseTypedEntityHook provides default no-op implementations for TypedEntityHook[T].
type BaseTypedEntityHook[T any] struct{}

func (BaseTypedEntityHook[T]) BeforeCreate(ctx context.Context, entity *T) Err                 { return nil }
func (BaseTypedEntityHook[T]) AfterCreate(ctx context.Context, entity *T, err Err)              {}
func (BaseTypedEntityHook[T]) BeforeUpdate(ctx context.Context, before *T, current *T) Err     { return nil }
func (BaseTypedEntityHook[T]) AfterUpdate(ctx context.Context, before *T, current *T, err Err) {}
func (BaseTypedEntityHook[T]) BeforeDelete(ctx context.Context, entity *T) Err                 { return nil }
func (BaseTypedEntityHook[T]) AfterDelete(ctx context.Context, entity *T, err Err)              {}

type typedHookAdapter[T any] struct {
	hook TypedEntityHook[T]
}

func (a *typedHookAdapter[T]) BeforeCreate(ctx context.Context, entity any) Err {
	if v, ok := entity.(*T); ok {
		return a.hook.BeforeCreate(ctx, v)
	}
	return nil
}

func (a *typedHookAdapter[T]) AfterCreate(ctx context.Context, entity any, err Err) {
	if v, ok := entity.(*T); ok {
		a.hook.AfterCreate(ctx, v, err)
	}
}

func (a *typedHookAdapter[T]) BeforeUpdate(ctx context.Context, before any, current any) Err {
	c, okC := current.(*T)
	if !okC {
		return nil
	}
	var b *T
	if before != nil {
		b, _ = before.(*T)
	}
	return a.hook.BeforeUpdate(ctx, b, c)
}

func (a *typedHookAdapter[T]) AfterUpdate(ctx context.Context, before any, current any, err Err) {
	c, okC := current.(*T)
	if !okC {
		return
	}
	var b *T
	if before != nil {
		b, _ = before.(*T)
	}
	a.hook.AfterUpdate(ctx, b, c, err)
}

func (a *typedHookAdapter[T]) BeforeDelete(ctx context.Context, entity any) Err {
	if v, ok := entity.(*T); ok {
		return a.hook.BeforeDelete(ctx, v)
	}
	return nil
}

func (a *typedHookAdapter[T]) AfterDelete(ctx context.Context, entity any, err Err) {
	if v, ok := entity.(*T); ok {
		a.hook.AfterDelete(ctx, v, err)
	}
}

// In-process registry for default and tenant entity hooks
var (
	entityHooksMu      sync.RWMutex
	defaultEntityHooks = make(map[string][]EntityHook)
	tenantEntityHooks  = make(map[string]map[string][]EntityHook) // mnemonic -> entityKey -> []EntityHook
)

func cleanEntityKey(key string) string {
	return strings.ToLower(strings.TrimSpace(key))
}

// DeriveEntityKey derives standard canonical lookup keys for struct type T.
func DeriveEntityKey[T any]() string {
	t := reflect.TypeFor[T]()
	for t.Kind() == reflect.Pointer || t.Kind() == reflect.Slice {
		t = t.Elem()
	}
	pkg := t.PkgPath()
	parts := strings.Split(pkg, "/")
	shortPkg := parts[len(parts)-1]
	schema := ToSnakeCase(strings.TrimSuffix(shortPkg, MODEL_SUFFIX))
	return strings.ToLower(schema + "." + t.Name())
}

// RegisterDefaultEntityHook registers an in-process hook for all tenants.
func RegisterDefaultEntityHook(entityKey string, hook EntityHook) {
	entityHooksMu.Lock()
	defer entityHooksMu.Unlock()
	k := cleanEntityKey(entityKey)
	defaultEntityHooks[k] = append(defaultEntityHooks[k], hook)
}

// RegisterDefaultTypedEntityHook registers a type-safe default hook for struct T.
func RegisterDefaultTypedEntityHook[T any](hook TypedEntityHook[T]) {
	k := DeriveEntityKey[T]()
	RegisterDefaultEntityHook(k, &typedHookAdapter[T]{hook: hook})
}

// RegisterTenantEntityHook registers an in-process hook for a specific tenant mnemonic.
func RegisterTenantEntityHook(mnemonic, entityKey string, hook EntityHook) {
	entityHooksMu.Lock()
	defer entityHooksMu.Unlock()
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	k := cleanEntityKey(entityKey)
	if tenantEntityHooks[m] == nil {
		tenantEntityHooks[m] = make(map[string][]EntityHook)
	}
	tenantEntityHooks[m][k] = append(tenantEntityHooks[m][k], hook)
}

// RegisterTenantTypedEntityHook registers a type-safe hook for struct T under a tenant mnemonic.
func RegisterTenantTypedEntityHook[T any](mnemonic string, hook TypedEntityHook[T]) {
	k := DeriveEntityKey[T]()
	RegisterTenantEntityHook(mnemonic, k, &typedHookAdapter[T]{hook: hook})
}

// GetRegisteredEntityKeys returns all entity keys registered for a given tenant (both default and tenant-specific).
func GetRegisteredEntityKeys(mnemonic string) []string {
	entityHooksMu.RLock()
	defer entityHooksMu.RUnlock()
	keysMap := make(map[string]bool)
	for k := range defaultEntityHooks {
		keysMap[k] = true
	}
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	if th, ok := tenantEntityHooks[m]; ok {
		for k := range th {
			keysMap[k] = true
		}
	}
	out := make([]string, 0, len(keysMap))
	for k := range keysMap {
		out = append(out, k)
	}
	return out
}

func getLocalHooksLocked(mnemonic, entityKey string) []EntityHook {
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	cleanKey := cleanEntityKey(entityKey)
	var hooks []EntityHook
	hooks = append(hooks, defaultEntityHooks[cleanKey]...)
	if idx := strings.Index(cleanKey, "."); idx != -1 {
		hooks = append(hooks, defaultEntityHooks[cleanKey[idx+1:]]...)
	}
	if th, ok := tenantEntityHooks[m]; ok {
		hooks = append(hooks, th[cleanKey]...)
		if idx := strings.Index(cleanKey, "."); idx != -1 {
			hooks = append(hooks, th[cleanKey[idx+1:]]...)
		}
	}
	return hooks
}

func checkEntityHookCapabilities(milestone hookMilestone, current any) bool {
	if current == nil {
		return true
	}
	if milestone == MilestoneBeforeUpdate || milestone == MilestoneAfterUpdate {
		if _, ok := current.(IsUpdatable); !ok {
			return false
		}
	}
	if milestone == MilestoneBeforeDelete || milestone == MilestoneAfterDelete {
		if _, ok := current.(IsDeletable); !ok {
			return false
		}
	}
	return true
}

// RunEntityHook executes:
// 1. In-process Default Entity Hooks
// 2. In-process Tenant Entity Hooks
// 3. Out-of-process Tenant Worker Proxy (if registered for mnemonic)
func RunEntityHook(ctx context.Context, mnemonic string, milestone hookMilestone, entityKey string, before any, current any) Err {
	if !checkEntityHookCapabilities(milestone, current) {
		return nil
	}
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	cleanKey := cleanEntityKey(entityKey)

	// 1 & 2. Run in-process default and tenant hooks
	entityHooksMu.RLock()
	localHooks := getLocalHooksLocked(m, cleanKey)
	entityHooksMu.RUnlock()

	for _, h := range localHooks {
		if err := executeSingleHook(ctx, milestone, h, before, current); err != nil {
			return err
		}
	}

	// 3. Run out-of-process tenant worker (IPC) if loaded
	if proxy := getTenantWorkerProxy(m); proxy != nil {
		if proxy.HasEntityHook(cleanKey) {
			if err := proxy.DispatchEntityHook(ctx, milestone, cleanKey, before, current); err != nil {
				return err
			}
		}
	}

	return nil
}

// RunAfterEntityHook runs post-transaction entity lifecycle hooks across default hooks,
// tenant hooks, and out-of-process tenant worker proxies, passing execErr (nil on commit).
func RunAfterEntityHook(ctx context.Context, mnemonic string, milestone hookMilestone, entityKey string, before any, current any, execErr Err) {
	if !checkEntityHookCapabilities(milestone, current) {
		return
	}
	m := strings.ToLower(strings.TrimSpace(mnemonic))
	cleanKey := cleanEntityKey(entityKey)

	entityHooksMu.RLock()
	localHooks := getLocalHooksLocked(m, cleanKey)
	entityHooksMu.RUnlock()

	for _, h := range localHooks {
		executeSingleAfterHook(ctx, milestone, h, before, current, execErr)
	}

	if proxy := getTenantWorkerProxy(m); proxy != nil {
		if proxy.HasEntityHook(cleanKey) {
			proxy.DispatchAfterEntityHook(ctx, milestone, cleanKey, before, current, execErr)
		}
	}
}

func executeSingleHook(ctx context.Context, milestone hookMilestone, h EntityHook, before any, current any) Err {
	switch milestone {
	case MilestoneBeforeCreate:
		return h.BeforeCreate(ctx, current)
	case MilestoneAfterCreate:
		h.AfterCreate(ctx, current, nil)
	case MilestoneBeforeUpdate:
		return h.BeforeUpdate(ctx, before, current)
	case MilestoneAfterUpdate:
		h.AfterUpdate(ctx, before, current, nil)
	case MilestoneBeforeDelete:
		return h.BeforeDelete(ctx, current)
	case MilestoneAfterDelete:
		h.AfterDelete(ctx, current, nil)
	}
	return nil
}

func executeSingleAfterHook(ctx context.Context, milestone hookMilestone, h EntityHook, before any, current any, execErr Err) {
	switch milestone {
	case MilestoneAfterCreate:
		h.AfterCreate(ctx, current, execErr)
	case MilestoneAfterUpdate:
		h.AfterUpdate(ctx, before, current, execErr)
	case MilestoneAfterDelete:
		h.AfterDelete(ctx, current, execErr)
	}
}
