package runtime

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func testCfg() LoopConfig {
	return LoopConfig{MaxSteps: 10, MaxTokens: 100_000, StepTimeout: 5 * time.Second}
}

// 场景 1：正常完成。
func TestLoop_HappyPath(t *testing.T) {
	echo := &EchoTool{}
	planner := &MockPlanner{Script: []Decision{
		toolDecision("c1", "echo", `{"m":"hi"}`),
		toolDecision("c2", "echo", `{"m":"yo"}`),
		finalDecision("全部完成"),
	}}
	store := NewMemStore()
	rt := New(planner, NewRegistry(echo), store, testCfg())
	st := NewState("run-1", "测试目标")

	if err := rt.Run(context.Background(), st); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if st.Exec.Status != StatusCompleted {
		t.Errorf("status = %s, want completed", st.Exec.Status)
	}
	if st.FinalAnswer != "全部完成" {
		t.Errorf("FinalAnswer = %q, want 全部完成", st.FinalAnswer)
	}
	if len(st.Observations) != 2 {
		t.Errorf("observations = %d, want 2", len(st.Observations))
	}
	if echo.Calls() != 2 {
		t.Errorf("echo calls = %d, want 2", echo.Calls())
	}
	if st.TotalTokens() == 0 {
		t.Error("token usage should be accumulated")
	}

	// 完成必须已落盘 —— 否则客户端看到成功但状态丢了
	saved, err := store.Load(context.Background(), "run-1")
	if err != nil {
		t.Fatalf("state not persisted: %v", err)
	}
	if saved.Exec.Status != StatusCompleted {
		t.Errorf("persisted status = %s, want completed", saved.Exec.Status)
	}
}

// 场景 2：步数超限。
func TestLoop_StepLimit(t *testing.T) {
	// planner 永远要求调工具，但每次参数不同（避免触发停滞检测）
	planner := &countingPlanner{}
	cfg := testCfg()
	cfg.MaxSteps = 3
	rt := New(planner, NewRegistry(&EchoTool{}), NewMemStore(), cfg)
	st := NewState("run-1", "无限任务")

	err := rt.Run(context.Background(), st)

	if !errors.Is(err, ErrStepLimit) {
		t.Errorf("err = %v, want ErrStepLimit", err)
	}
	if st.Exec.Status != StatusFailed {
		t.Errorf("status = %s, want failed", st.Exec.Status)
	}
	if st.Exec.Step > cfg.MaxSteps {
		t.Errorf("step = %d, should not exceed MaxSteps=%d", st.Exec.Step, cfg.MaxSteps)
	}
}

// 场景 3：工具失败，错误写回 observation，循环继续。
//
// 这是 Agent Runtime 的核心设计哲学：模型是会犯错的组件，
// Runtime 提供可纠正的反馈回路，而不是遇错即崩。
func TestLoop_ToolFailureFedBack(t *testing.T) {
	flaky := &FlakyTool{FailTimes: 1}
	planner := &MockPlanner{Script: []Decision{
		toolDecision("c1", "flaky", `{"try":1}`),
		toolDecision("c2", "flaky", `{"try":2}`),
		finalDecision("恢复后完成"),
	}}
	rt := New(planner, NewRegistry(flaky), NewMemStore(), testCfg())
	st := NewState("run-1", "含失败的任务")

	if err := rt.Run(context.Background(), st); err != nil {
		t.Fatalf("loop should survive a tool failure, got %v", err)
	}

	if st.Exec.Status != StatusCompleted {
		t.Errorf("status = %s, want completed", st.Exec.Status)
	}
	if len(st.Observations) != 2 {
		t.Fatalf("observations = %d, want 2", len(st.Observations))
	}
	if st.Observations[0].Error == "" {
		t.Error("第一次失败应记录在 observation 里，供模型看到")
	}
	if st.Observations[1].Error != "" {
		t.Error("第二次应成功")
	}

	// 失败信息要进 message 历史，模型下一轮才看得见
	var sawToolError bool
	for _, m := range st.Messages {
		if m.Role == RoleTool && strings.Contains(m.Content, "ERROR") {
			sawToolError = true
		}
	}
	if !sawToolError {
		t.Error("工具错误应出现在 message 历史中")
	}
}

// 场景 4：停滞循环。
func TestLoop_PoisonLoop(t *testing.T) {
	echo := &EchoTool{}
	planner := &LoopingPlanner{Call: *mustCall("same", "echo", `{"m":"stuck"}`)}
	cfg := testCfg()
	cfg.MaxSteps = 50 // 故意放大，确保是停滞检测而非步数上限触发
	rt := New(planner, NewRegistry(echo), NewMemStore(), cfg)
	st := NewState("run-1", "会卡住的任务")

	err := rt.Run(context.Background(), st)

	if !errors.Is(err, ErrPoisonLoop) {
		t.Errorf("err = %v, want ErrPoisonLoop", err)
	}
	if st.Exec.Status != StatusFailed {
		t.Errorf("status = %s, want failed", st.Exec.Status)
	}
	if st.Exec.Step >= 50 {
		t.Error("应由停滞检测提前中断，而不是跑到步数上限")
	}
}

// 场景 5：外部取消。
func TestLoop_ContextCancelled(t *testing.T) {
	planner := &countingPlanner{}
	rt := New(planner, NewRegistry(&EchoTool{}), NewMemStore(), testCfg())
	st := NewState("run-1", "会被取消的任务")

	ctx, cancel := context.WithCancel(context.Background())
	cancel() // 立刻取消

	err := rt.Run(ctx, st)

	if err == nil {
		t.Fatal("expected an error on cancelled context")
	}
	if st.Exec.Status != StatusCancelled {
		t.Errorf("status = %s, want cancelled", st.Exec.Status)
	}
	if planner.calls != 0 {
		t.Errorf("planner called %d times after cancel, want 0", planner.calls)
	}
}

// TestLoop_TokenLimit token 预算超限要终止。
func TestLoop_TokenLimit(t *testing.T) {
	planner := &countingPlanner{}
	cfg := testCfg()
	cfg.MaxTokens = 200 // MockPlanner 每次消耗 150
	rt := New(planner, NewRegistry(&EchoTool{}), NewMemStore(), cfg)
	st := NewState("run-1", "烧 token 的任务")

	err := rt.Run(context.Background(), st)

	if !errors.Is(err, ErrTokenLimit) {
		t.Errorf("err = %v, want ErrTokenLimit", err)
	}
}

// TestLoop_CheckpointEveryStep 每步都要落盘，否则崩溃只能从头重跑。
func TestLoop_CheckpointEveryStep(t *testing.T) {
	planner := &MockPlanner{Script: []Decision{
		toolDecision("c1", "echo", `{"m":"a"}`),
		toolDecision("c2", "echo", `{"m":"b"}`),
		finalDecision("done"),
	}}
	store := &countingStore{MemStore: NewMemStore()}
	rt := New(planner, NewRegistry(&EchoTool{}), store, testCfg())

	if err := rt.Run(context.Background(), NewState("run-1", "goal")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	// 2 次工具步 checkpoint + 1 次完成落盘
	if store.saves < 3 {
		t.Errorf("Save called %d times, want >= 3（每步 checkpoint + 完成落盘）", store.saves)
	}
}

// ---------- 测试辅助 ----------

// countingPlanner 永远返回参数不同的工具调用，避免触发停滞检测。
type countingPlanner struct{ calls int }

func (p *countingPlanner) Next(ctx context.Context, c *Context) (*Decision, Usage, error) {
	if err := ctx.Err(); err != nil {
		return nil, Usage{}, err
	}
	p.calls++
	d := toolDecision("c"+itoa(p.calls), "echo", `{"m":"`+itoa(p.calls)+`"}`)
	return &d, Usage{In: 100, Out: 50}, nil
}

type countingStore struct {
	*MemStore
	saves int
}

func (s *countingStore) Save(ctx context.Context, st *AgentState) error {
	s.saves++
	return s.MemStore.Save(ctx, st)
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for n > 0 {
		b = append([]byte{byte('0' + n%10)}, b...)
		n /= 10
	}
	return string(b)
}
