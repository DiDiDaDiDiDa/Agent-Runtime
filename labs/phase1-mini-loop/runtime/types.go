// Package runtime 是一个最小但结构完整的 Agent Runtime。
//
// 设计约束（刻意的）：
//   - 本包不 import 任何 LLM SDK。模型调用通过 Planner 接口注入，
//     因此全部单测可离线运行。
//   - 所有副作用（模型调用、工具执行、持久化）都在接口后面，
//     便于用 Mock 替换。
package runtime

import (
	"encoding/json"
	"time"
)

// ---------- 对话层（L1）----------

// Role 是消息角色。
type Role string

const (
	RoleSystem    Role = "system"
	RoleUser      Role = "user"
	RoleAssistant Role = "assistant"
	RoleTool      Role = "tool"
)

// ToolCall 是模型请求的一次工具调用。
//
// ID 由模型生成，是工具去重与幂等的天然键 —— 不要自己重新生成，
// 否则恢复时无法识别「这次调用是否已执行过」。
type ToolCall struct {
	ID        string          `json:"id"`
	Name      string          `json:"name"`
	Arguments json.RawMessage `json:"arguments"`
}

// Message 是一条对话消息。
type Message struct {
	Role       Role       `json:"role"`
	Content    string     `json:"content,omitempty"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`
	ToolCallID string     `json:"tool_call_id,omitempty"`
	Tokens     int        `json:"tokens"`
	CreatedAt  time.Time  `json:"created_at"`
}

// Observation 是一次工具执行的结果。
//
// 注意 Error 字段：工具失败时也要写回 state，让模型看到失败原因并自纠。
// 直接 return error 会让本可自愈的问题变成整个 run 失败。
type Observation struct {
	ToolCallID string        `json:"tool_call_id"`
	CallKey    string        `json:"call_key"` // name+argsHash，供停滞检测
	Output     string        `json:"output"`
	Error      string        `json:"error,omitempty"`
	Duration   time.Duration `json:"duration"`
	Truncated  bool          `json:"truncated"`
}

// Usage 是一次模型调用的 token 消耗。
type Usage struct {
	In  int `json:"in"`
	Out int `json:"out"`
}

// Decision 是 Planner 对「下一步做什么」的决定。
type Decision struct {
	Thought  string    `json:"thought,omitempty"`
	ToolCall *ToolCall `json:"tool_call,omitempty"`
	Answer   string    `json:"answer,omitempty"`
}

// IsFinal 报告该决定是否为终态（给出最终答案，不再调用工具）。
func (d *Decision) IsFinal() bool { return d.ToolCall == nil }

// ---------- 上下文（供 Planner 使用）----------

// Context 是交给 Planner 的只读视图。
//
// 之所以不直接把 *AgentState 传给 Planner：Planner 不该有权修改状态，
// 状态变更必须经由 Runtime，这样审计与 checkpoint 才有单一入口。
type Context struct {
	Goal         string
	Messages     []Message
	Observations []Observation
	Step         int
	ToolSpecs    []ToolSpec
}
