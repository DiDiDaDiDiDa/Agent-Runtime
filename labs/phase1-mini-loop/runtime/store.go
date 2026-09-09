package runtime

import (
	"context"
	"encoding/json"
	"sync"
	"time"
)

// ToolExecStatus 是工具执行日志的状态。
type ToolExecStatus string

const (
	// ToolPending 已记录但未确认完成 —— 崩溃恢复时状态不明，需按幂等声明决策。
	ToolPending   ToolExecStatus = "pending"
	ToolSucceeded ToolExecStatus = "succeeded"
	ToolFailed    ToolExecStatus = "failed"
)

// ToolExecLog 是一次工具执行的日志，用于幂等与崩溃恢复。
//
// 写入顺序必须是「先 pending，再执行工具，最后写结果」（write-ahead log）。
// 反过来的话，崩溃后完全无法判断工具是否已执行。
type ToolExecLog struct {
	RunID      string         `json:"run_id"`
	ToolCallID string         `json:"tool_call_id"`
	ToolName   string         `json:"tool_name"`
	Status     ToolExecStatus `json:"status"`
	Output     string         `json:"output,omitempty"`
	Error      string         `json:"error,omitempty"`
	StartedAt  time.Time      `json:"started_at"`
	FinishedAt *time.Time     `json:"finished_at,omitempty"`
}

// Store 是状态持久化接口。
type Store interface {
	// Save 落盘状态。实现应做乐观锁校验，冲突时返回 ErrVersionConflict。
	Save(ctx context.Context, st *AgentState) error
	// Load 读取状态。不存在时返回 ErrRunNotFound。
	Load(ctx context.Context, runID string) (*AgentState, error)

	GetToolLog(ctx context.Context, runID, callID string) (*ToolExecLog, error)
	PutToolLog(ctx context.Context, log *ToolExecLog) error
}

// MemStore 是内存实现，用于单测与 Demo（已提供，无需你写）。
//
// 刻意做深拷贝（走 JSON 序列化）：避免调用方持有的指针与 store 内部共享，
// 否则「未 Save 的修改也生效了」会掩盖 checkpoint 时机的 bug。
type MemStore struct {
	mu    sync.RWMutex
	runs  map[string][]byte
	vers  map[string]int64
	tlogs map[string]*ToolExecLog
}

// NewMemStore 创建内存 Store。
func NewMemStore() *MemStore {
	return &MemStore{
		runs:  make(map[string][]byte),
		vers:  make(map[string]int64),
		tlogs: make(map[string]*ToolExecLog),
	}
}

func (m *MemStore) Save(ctx context.Context, st *AgentState) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	m.mu.Lock()
	defer m.mu.Unlock()

	// TransitionTo 会递增 Version，Save 也会递增。CAS 只拒绝落后写入：
	// 内存版本 < 已落盘版本 才是冲突，等于或超前都允许（本 actor 的合法推进）。
	if cur, ok := m.vers[st.Meta.RunID]; ok && st.Exec.Version < cur {
		return ErrVersionConflict
	}
	st.Exec.Version++
	st.Meta.UpdatedAt = time.Now().UTC()

	b, err := json.Marshal(st)
	if err != nil {
		return err
	}
	m.runs[st.Meta.RunID] = b
	m.vers[st.Meta.RunID] = st.Exec.Version
	return nil
}

func (m *MemStore) Load(ctx context.Context, runID string) (*AgentState, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	m.mu.RLock()
	defer m.mu.RUnlock()

	b, ok := m.runs[runID]
	if !ok {
		return nil, ErrRunNotFound
	}
	var st AgentState
	if err := json.Unmarshal(b, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func (m *MemStore) GetToolLog(ctx context.Context, runID, callID string) (*ToolExecLog, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	l, ok := m.tlogs[runID+"/"+callID]
	if !ok {
		return nil, ErrRunNotFound
	}
	cp := *l
	return &cp, nil
}

func (m *MemStore) PutToolLog(ctx context.Context, l *ToolExecLog) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cp := *l
	m.tlogs[l.RunID+"/"+l.ToolCallID] = &cp
	return nil
}
