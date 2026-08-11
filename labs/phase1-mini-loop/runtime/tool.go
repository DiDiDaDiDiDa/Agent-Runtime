package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
)

// RecoveryMode 是不幂等工具在崩溃恢复时的兜底策略。
type RecoveryMode int

const (
	// RecoveryRetry 直接重试。仅适用于只读或幂等工具。
	RecoveryRetry RecoveryMode = iota
	// RecoveryFail 标记失败，不重试。适用于有副作用且不幂等的工具。
	RecoveryFail
	// RecoveryRequireHuman 挂起等人工确认。适用于高危副作用（转账、发邮件）。
	RecoveryRequireHuman
)

// ToolSpec 是工具的声明。
//
// 关键设计：Idempotent 与 HasSideEffect 必须由工具**自己声明**，
// Runtime 无法猜测。Runtime 的责任是根据声明选择正确的恢复策略。
type ToolSpec struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Schema      json.RawMessage `json:"input_schema"`

	Idempotent    bool         `json:"idempotent"`
	HasSideEffect bool         `json:"has_side_effect"`
	RecoveryMode  RecoveryMode `json:"recovery_mode"`
}

// Tool 是一个可被模型调用的工具。
type Tool interface {
	Spec() ToolSpec
	Invoke(ctx context.Context, args json.RawMessage) (string, error)
}

// Registry 是工具注册表。
type Registry interface {
	Register(t Tool) error
	Get(name string) (Tool, bool)
	Specs() []ToolSpec
}

// MapRegistry 是基于 map 的 Registry 实现（已提供，无需你写）。
type MapRegistry struct {
	mu    sync.RWMutex
	tools map[string]Tool
	order []string // 保持注册顺序，让 Specs() 输出稳定
}

// NewRegistry 创建一个空注册表。
func NewRegistry(tools ...Tool) *MapRegistry {
	r := &MapRegistry{tools: make(map[string]Tool)}
	for _, t := range tools {
		if err := r.Register(t); err != nil {
			panic(err)
		}
	}
	return r
}

func (r *MapRegistry) Register(t Tool) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	name := t.Spec().Name
	if name == "" {
		return fmt.Errorf("tool name must not be empty")
	}
	if _, dup := r.tools[name]; dup {
		return fmt.Errorf("tool %q already registered", name)
	}
	r.tools[name] = t
	r.order = append(r.order, name)
	return nil
}

func (r *MapRegistry) Get(name string) (Tool, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()
	t, ok := r.tools[name]
	return t, ok
}

func (r *MapRegistry) Specs() []ToolSpec {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]ToolSpec, 0, len(r.order))
	for _, n := range r.order {
		out = append(out, r.tools[n].Spec())
	}
	return out
}

// AvailableNames 返回已注册工具名，用于给模型的错误提示。
func (r *MapRegistry) AvailableNames() []string {
	r.mu.RLock()
	defer r.mu.RUnlock()
	out := make([]string, len(r.order))
	copy(out, r.order)
	return out
}
