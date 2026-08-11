package runtime

import (
	"context"
	"errors"
	"testing"
)

// TestResume_NoDoubleExecution 是整个 Lab 最重要的测试。
//
// 场景：工具已执行，但 checkpoint 前进程崩溃。恢复后工具**不能**再执行一次。
// 不做幂等的「自动恢复」= 自动重复副作用，这是生产事故级别的问题。
func TestResume_NoDoubleExecution(t *testing.T) {
	tool := &SideEffectTool{Mode: RecoveryRetry}
	store := NewMemStore()

	planner := &MockPlanner{Script: []Decision{
		toolDecision("c1", "transfer_money", `{"to":"张三","amount":1000}`),
		finalDecision("转账完成"),
	}}

	// 第一次运行：工具执行后、checkpoint 前崩溃
	rt1 := New(planner, NewRegistry(tool), store, testCfg())
	crash := errors.New("simulated OOM kill")
	rt1.Hooks.AfterToolBeforeCheckpoint = func(st *AgentState) error { return crash }

	st := NewState("run-1", "给张三转 1000")
	// 先把初始状态落盘，模拟真实流程（Create 时已存在记录）
	if err := store.Save(context.Background(), st); err != nil {
		t.Fatalf("initial save: %v", err)
	}

	err := rt1.Run(context.Background(), st)
	if err == nil {
		t.Fatal("expected the injected crash error")
	}
	if tool.Calls() != 1 {
		t.Fatalf("after crash, tool calls = %d, want 1", tool.Calls())
	}

	// 恢复：换新的 Runtime 实例（模拟进程重启），planner 脚本重置
	planner2 := &MockPlanner{Script: []Decision{
		toolDecision("c1", "transfer_money", `{"to":"张三","amount":1000}`),
		finalDecision("转账完成"),
	}}
	rt2 := New(planner2, NewRegistry(tool), store, testCfg())

	if err := rt2.Resume(context.Background(), "run-1"); err != nil {
		t.Fatalf("resume failed: %v", err)
	}

	// 核心断言
	if tool.Calls() != 1 {
		t.Errorf("工具总共执行了 %d 次，want 1 —— 恢复导致副作用重复", tool.Calls())
	}
}

// TestResume_TerminalNotResumable 终态不可恢复。
func TestResume_TerminalNotResumable(t *testing.T) {
	store := NewMemStore()
	st := NewState("run-1", "goal")
	_ = st.Exec.Terminate(StatusCompleted, nil)
	if err := store.Save(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}

	rt := New(&MockPlanner{}, NewRegistry(&EchoTool{}), store, testCfg())
	err := rt.Resume(context.Background(), "run-1")

	if !errors.Is(err, ErrNotResumable) {
		t.Errorf("err = %v, want ErrNotResumable", err)
	}
}

// TestResume_NotFound 不存在的 run。
func TestResume_NotFound(t *testing.T) {
	rt := New(&MockPlanner{}, NewRegistry(&EchoTool{}), NewMemStore(), testCfg())

	err := rt.Resume(context.Background(), "nope")

	if !errors.Is(err, ErrRunNotFound) {
		t.Errorf("err = %v, want ErrRunNotFound", err)
	}
}

// TestRecoveryDecision 按 ToolSpec 声明决定 pending 态的恢复策略。
//
// 关键：幂等性不是 Runtime 能猜的，必须由工具声明。
func TestRecoveryDecision(t *testing.T) {
	ex := NewExecutor(NewRegistry(), NewMemStore())

	cases := []struct {
		name string
		spec ToolSpec
		want RecoveryMode
	}{
		{"幂等只读工具直接重试",
			ToolSpec{Idempotent: true}, RecoveryRetry},
		{"幂等但有副作用（支持幂等键）仍可重试",
			ToolSpec{Idempotent: true, HasSideEffect: true}, RecoveryRetry},
		{"不幂等有副作用，按声明的 RecoveryMode",
			ToolSpec{Idempotent: false, HasSideEffect: true, RecoveryMode: RecoveryRequireHuman},
			RecoveryRequireHuman},
		{"不幂等有副作用且声明 Fail",
			ToolSpec{Idempotent: false, HasSideEffect: true, RecoveryMode: RecoveryFail},
			RecoveryFail},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := ex.recoveryDecision(c.spec); got != c.want {
				t.Errorf("recoveryDecision = %v, want %v", got, c.want)
			}
		})
	}
}

// TestResume_SideEffectToolRequiresHuman 不幂等工具停在 pending 时，
// 不能自动恢复，要报告需人工确认。
func TestResume_SideEffectToolRequiresHuman(t *testing.T) {
	tool := &SideEffectTool{Mode: RecoveryRequireHuman}
	store := NewMemStore()

	// 手工构造「停在 waiting_tool 且工具日志为 pending」的状态
	st := NewState("run-1", "转账")
	_ = st.Exec.TransitionTo(StatusPlanning)
	_ = st.Exec.TransitionTo(StatusExecuting)
	_ = st.Exec.TransitionTo(StatusWaitingTool)
	st.Messages = append(st.Messages, Message{
		Role:      RoleAssistant,
		ToolCalls: []ToolCall{*mustCall("c1", "transfer_money", `{"amount":1000}`)},
	})
	if err := store.Save(context.Background(), st); err != nil {
		t.Fatalf("save: %v", err)
	}
	if err := store.PutToolLog(context.Background(), &ToolExecLog{
		RunID: "run-1", ToolCallID: "c1", ToolName: "transfer_money", Status: ToolPending,
	}); err != nil {
		t.Fatalf("put tool log: %v", err)
	}

	rt := New(&MockPlanner{}, NewRegistry(tool), store, testCfg())
	err := rt.Resume(context.Background(), "run-1")

	if err == nil {
		t.Fatal("不幂等工具停在 pending 态时不应自动恢复")
	}
	if tool.Calls() != 0 {
		t.Errorf("tool executed %d times, want 0 —— 状态不明时不能盲目重试", tool.Calls())
	}
}
