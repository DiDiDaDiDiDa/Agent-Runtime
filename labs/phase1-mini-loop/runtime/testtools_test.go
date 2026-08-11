package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync/atomic"
	"time"
)

// ---------- 测试用工具（fixtures）----------

// EchoTool 回显参数，幂等无副作用。
type EchoTool struct{ calls atomic.Int64 }

func (t *EchoTool) Calls() int64 { return t.calls.Load() }

func (t *EchoTool) Spec() ToolSpec {
	return ToolSpec{
		Name:        "echo",
		Description: "回显输入内容",
		Schema:      json.RawMessage(`{"type":"object","properties":{"m":{"type":"string"}}}`),
		Idempotent:  true,
	}
}

func (t *EchoTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	t.calls.Add(1)
	var in struct{ M string }
	if err := json.Unmarshal(args, &in); err != nil {
		return "", NewModelOutputError("tool.bad_args", "参数不是合法 JSON", err)
	}
	return "echo: " + in.M, nil
}

// FlakyTool 前 FailTimes 次失败，之后成功。用于测试重试与错误回写。
type FlakyTool struct {
	FailTimes int64
	calls     atomic.Int64
}

func (t *FlakyTool) Calls() int64 { return t.calls.Load() }

func (t *FlakyTool) Spec() ToolSpec {
	return ToolSpec{
		Name:        "flaky",
		Description: "不稳定的测试工具",
		Schema:      json.RawMessage(`{"type":"object"}`),
		Idempotent:  true,
	}
}

func (t *FlakyTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	n := t.calls.Add(1)
	if n <= t.FailTimes {
		return "", &RuntimeError{
			Class: ClassTransient, Code: "tool.unavailable",
			Message: fmt.Sprintf("第 %d 次调用失败", n), FeedToModel: true,
		}
	}
	return "flaky ok", nil
}

// AlwaysFailTool 永远失败。
type AlwaysFailTool struct{ calls atomic.Int64 }

func (t *AlwaysFailTool) Calls() int64 { return t.calls.Load() }

func (t *AlwaysFailTool) Spec() ToolSpec {
	return ToolSpec{Name: "always_fail", Description: "总是失败",
		Schema: json.RawMessage(`{"type":"object"}`), Idempotent: true}
}

func (t *AlwaysFailTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	t.calls.Add(1)
	return "", errors.New("boom")
}

// SlowTool 睡眠指定时长，用于测试超时。
type SlowTool struct{ Delay time.Duration }

func (t *SlowTool) Spec() ToolSpec {
	return ToolSpec{Name: "slow", Description: "慢工具",
		Schema: json.RawMessage(`{"type":"object"}`), Idempotent: true}
}

func (t *SlowTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	select {
	case <-time.After(t.Delay):
		return "slow done", nil
	case <-ctx.Done():
		return "", &RuntimeError{Class: ClassTimeout, Code: "tool.timeout",
			Message: "工具执行超时", Cause: ctx.Err(), FeedToModel: true}
	}
}

// SideEffectTool 有副作用且不幂等，用于测试恢复策略。
type SideEffectTool struct {
	calls atomic.Int64
	Mode  RecoveryMode
}

func (t *SideEffectTool) Calls() int64 { return t.calls.Load() }

func (t *SideEffectTool) Spec() ToolSpec {
	return ToolSpec{
		Name: "transfer_money", Description: "转账（不幂等，有副作用）",
		Schema:        json.RawMessage(`{"type":"object"}`),
		Idempotent:    false,
		HasSideEffect: true,
		RecoveryMode:  t.Mode,
	}
}

func (t *SideEffectTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	t.calls.Add(1)
	return "transferred", nil
}

// BigOutputTool 返回超长输出，用于测试截断。
type BigOutputTool struct{ Size int }

func (t *BigOutputTool) Spec() ToolSpec {
	return ToolSpec{Name: "big", Description: "返回大量数据",
		Schema: json.RawMessage(`{"type":"object"}`), Idempotent: true}
}

func (t *BigOutputTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	buf := make([]byte, t.Size)
	for i := range buf {
		buf[i] = 'x'
	}
	return string(buf), nil
}

// ---------- 辅助构造 ----------

func mustCall(id, name, args string) *ToolCall {
	return &ToolCall{ID: id, Name: name, Arguments: json.RawMessage(args)}
}

func toolDecision(id, name, args string) Decision {
	return Decision{Thought: "调用 " + name, ToolCall: mustCall(id, name, args)}
}

func finalDecision(answer string) Decision {
	return Decision{Answer: answer}
}
