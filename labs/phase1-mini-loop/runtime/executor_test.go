package runtime

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestExecute_Success(t *testing.T) {
	echo := &EchoTool{}
	ex := NewExecutor(NewRegistry(echo), NewMemStore())

	obs := ex.Execute(context.Background(), "run-1", mustCall("c1", "echo", `{"m":"hi"}`))

	if obs.Error != "" {
		t.Fatalf("unexpected error: %s", obs.Error)
	}
	if obs.Output != "echo: hi" {
		t.Errorf("output = %q, want %q", obs.Output, "echo: hi")
	}
	if obs.ToolCallID != "c1" {
		t.Errorf("ToolCallID = %q, want c1", obs.ToolCallID)
	}
	if obs.CallKey == "" {
		t.Error("CallKey should be set for stuck detection")
	}
}

// TestExecute_UnknownToolFedBack 工具不存在时，不能返回 error，
// 而要构造带可用工具列表的 Observation 让模型自纠。
func TestExecute_UnknownToolFedBack(t *testing.T) {
	ex := NewExecutor(NewRegistry(&EchoTool{}), NewMemStore())

	obs := ex.Execute(context.Background(), "run-1", mustCall("c1", "ecoh", `{}`))

	if obs.Error == "" {
		t.Fatal("expected an error observation for unknown tool")
	}
	if !strings.Contains(obs.Error, "ecoh") {
		t.Errorf("error should name the bad tool, got %q", obs.Error)
	}
	if !strings.Contains(obs.Error, "echo") {
		t.Errorf("error should list available tools so the model can self-correct, got %q", obs.Error)
	}
}

// TestExecute_ToolErrorBecomesObservation 工具报错要变成 Observation.Error，
// 而不是让 Execute 返回 error。
func TestExecute_ToolErrorBecomesObservation(t *testing.T) {
	tool := &AlwaysFailTool{}
	ex := NewExecutor(NewRegistry(tool), NewMemStore())

	obs := ex.Execute(context.Background(), "run-1", mustCall("c1", "always_fail", `{}`))

	if obs.Error == "" {
		t.Fatal("tool failure should be recorded in Observation.Error")
	}
	if tool.Calls() != 1 {
		t.Errorf("tool calls = %d, want 1", tool.Calls())
	}
}

// TestExecute_IdempotentOnReplay 是本文件最重要的测试。
//
// 同一 ToolCallID 执行两次，工具只能真实被调用一次 —— 第二次直接返回日志里的旧结果。
// 这是崩溃恢复不重复副作用的基础。
func TestExecute_IdempotentOnReplay(t *testing.T) {
	tool := &SideEffectTool{Mode: RecoveryFail}
	store := NewMemStore()
	ex := NewExecutor(NewRegistry(tool), store)
	call := mustCall("c1", "transfer_money", `{"to":"张三","amount":1000}`)

	obs1 := ex.Execute(context.Background(), "run-1", call)
	if obs1.Error != "" {
		t.Fatalf("first call failed: %s", obs1.Error)
	}
	if tool.Calls() != 1 {
		t.Fatalf("after first call, tool calls = %d, want 1", tool.Calls())
	}

	// 重放同一个 call（模拟恢复后重跑该步）
	obs2 := ex.Execute(context.Background(), "run-1", call)

	if tool.Calls() != 1 {
		t.Errorf("tool executed %d times on replay, want 1 —— 副作用被重复了", tool.Calls())
	}
	if obs2.Output != obs1.Output {
		t.Errorf("replay output = %q, want cached %q", obs2.Output, obs1.Output)
	}
}

// TestExecute_WritesPendingBeforeInvoke 验证 write-ahead 顺序：
// 工具执行期间，日志里必须已有 pending 记录。
//
// 这是恢复能力的前提 —— 否则崩溃后无法判断工具是否已执行。
func TestExecute_WritesPendingBeforeInvoke(t *testing.T) {
	store := NewMemStore()
	var sawPending bool

	probe := &probeTool{onInvoke: func() {
		l, err := store.GetToolLog(context.Background(), "run-1", "c1")
		if err == nil && l.Status == ToolPending {
			sawPending = true
		}
	}}

	ex := NewExecutor(NewRegistry(probe), store)
	ex.Execute(context.Background(), "run-1", mustCall("c1", "probe", `{}`))

	if !sawPending {
		t.Error("工具执行时应已存在 pending 日志（write-ahead），否则崩溃后无法判定执行状态")
	}

	l, err := store.GetToolLog(context.Background(), "run-1", "c1")
	if err != nil {
		t.Fatalf("tool log missing after execute: %v", err)
	}
	if l.Status != ToolSucceeded {
		t.Errorf("final log status = %s, want succeeded", l.Status)
	}
	if l.FinishedAt == nil {
		t.Error("FinishedAt should be set on completion")
	}
}

// TestExecute_TruncatesLargeOutput 超长输出要截断并标记。
func TestExecute_TruncatesLargeOutput(t *testing.T) {
	ex := NewExecutor(NewRegistry(&BigOutputTool{Size: MaxObservationBytes * 3}), NewMemStore())

	obs := ex.Execute(context.Background(), "run-1", mustCall("c1", "big", `{}`))

	if !obs.Truncated {
		t.Error("Truncated should be true for oversized output")
	}
	if len(obs.Output) > MaxObservationBytes+64 {
		t.Errorf("output len = %d, should be capped near %d", len(obs.Output), MaxObservationBytes)
	}
}

// TestExecute_RespectsTimeout 单次工具调用要受 Executor.Timeout 约束。
func TestExecute_RespectsTimeout(t *testing.T) {
	ex := NewExecutor(NewRegistry(&SlowTool{Delay: 2 * time.Second}), NewMemStore())
	ex.Timeout = 50 * time.Millisecond

	start := time.Now()
	obs := ex.Execute(context.Background(), "run-1", mustCall("c1", "slow", `{}`))
	elapsed := time.Since(start)

	if obs.Error == "" {
		t.Error("expected timeout error in observation")
	}
	if elapsed > time.Second {
		t.Errorf("took %v, should have timed out near 50ms", elapsed)
	}
}

// probeTool 在 Invoke 时执行回调，用于观察执行期间的存储状态。
type probeTool struct{ onInvoke func() }

func (t *probeTool) Spec() ToolSpec {
	return ToolSpec{Name: "probe", Description: "探针", Idempotent: true}
}

func (t *probeTool) Invoke(ctx context.Context, args json.RawMessage) (string, error) {
	if t.onInvoke != nil {
		t.onInvoke()
	}
	return "probed", nil
}
