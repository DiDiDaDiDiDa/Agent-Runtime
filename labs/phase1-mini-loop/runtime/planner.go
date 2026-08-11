package runtime

import "context"

// Planner 决定下一步做什么。
//
// 这是 Runtime 与 LLM 的唯一边界。本包不 import 任何 LLM SDK，
// 真实实现放在 llm/ 子包（step3），单测用 MockPlanner（step2）。
type Planner interface {
	Next(ctx context.Context, c *Context) (*Decision, Usage, error)
}

// ---------- Mock 实现（已提供，供 step2 使用）----------

// MockPlanner 按预设脚本返回决定，不联网。
type MockPlanner struct {
	Script []Decision
	// Err 非空时，第 ErrAtCall 次调用返回该错误（用于测试重试）。
	Err       error
	ErrAtCall int

	calls int
}

// Calls 返回被调用次数。
func (m *MockPlanner) Calls() int { return m.calls }

func (m *MockPlanner) Next(ctx context.Context, c *Context) (*Decision, Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, Usage{}, err
	}
	m.calls++
	if m.Err != nil && m.calls == m.ErrAtCall {
		return nil, Usage{}, m.Err
	}
	usage := Usage{In: 100, Out: 50}
	if m.calls > len(m.Script) {
		// 脚本用尽 → 收尾，避免测试意外死循环
		return &Decision{Answer: "script exhausted"}, usage, nil
	}
	d := m.Script[m.calls-1]
	return &d, usage, nil
}

// LoopingPlanner 永远返回同一个工具调用，用于测试停滞检测。
type LoopingPlanner struct {
	Call ToolCall
}

func (p *LoopingPlanner) Next(ctx context.Context, c *Context) (*Decision, Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, Usage{}, err
	}
	tc := p.Call
	return &Decision{Thought: "再试一次", ToolCall: &tc}, Usage{In: 100, Out: 50}, nil
}
