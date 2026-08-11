package runtime

import (
	"context"
	"time"
)

// LoopConfig 是循环的资源守卫配置。
type LoopConfig struct {
	MaxSteps    int
	MaxTokens   int
	StepTimeout time.Duration
}

// DefaultConfig 返回一组保守的默认限额。
func DefaultConfig() LoopConfig {
	return LoopConfig{MaxSteps: 20, MaxTokens: 200_000, StepTimeout: 60 * time.Second}
}

// Runtime 是 Agent 执行引擎。
type Runtime struct {
	planner  Planner
	registry Registry
	store    Store
	executor *Executor
	detector *StuckDetector
	cfg      LoopConfig

	// Hooks 供测试注入崩溃点，生产为空。
	Hooks Hooks
}

// Hooks 是测试钩子。
type Hooks struct {
	// AfterToolBeforeCheckpoint 在工具执行后、checkpoint 前调用。
	// 返回非 nil 时循环立刻返回该错误 —— 用于模拟「工具已执行但状态未落盘」的崩溃。
	AfterToolBeforeCheckpoint func(st *AgentState) error
	// OnStep 每步开始时调用，用于观测。
	OnStep func(st *AgentState)
}

// New 创建 Runtime。
func New(p Planner, r Registry, s Store, cfg LoopConfig) *Runtime {
	return &Runtime{
		planner:  p,
		registry: r,
		store:    s,
		executor: NewExecutor(r, s),
		detector: NewStuckDetector(),
		cfg:      cfg,
	}
}

// ============================================================
// TODO(step2) —— 你要实现的第 5 块（核心）：Agent Loop
//
// 目标：让 loop_test.go 五个场景全绿：
//   1. TestLoop_HappyPath          正常完成
//   2. TestLoop_StepLimit          步数超限 → Failed
//   3. TestLoop_ToolFailureFedBack 工具失败 → 错误写回 observation，循环继续
//   4. TestLoop_PoisonLoop         停滞 → Failed(PoisonLoop)
//   5. TestLoop_ContextCancelled   ctx 取消 → Cancelled
//
// 骨架顺序（见 01-agent-loop.md §6，八个步骤）：
//   ① 检查 ctx.Err()                 → Cancelled
//   ② 资源守卫：Step / Tokens 超限    → Failed
//   ③ 组装 Context（st.Snapshot）
//   ④ 调 planner.Next（单步超时独立于全局）
//   ⑤ 累加 usage
//   ⑥ decision.IsFinal() → Complete 并落盘后返回
//   ⑦ 停滞检测 → Failed(PoisonLoop)
//   ⑧ 执行工具 → 写回 observation → Step++ → checkpoint
//
// 易错点：
//   - Complete 必须「落盘后」才返回，否则客户端看到成功但状态没存
//   - 工具失败也要 AppendObservation，不能 return error
//   - 每步都要 checkpoint，否则崩溃后只能从头重跑
// ============================================================

// Run 执行循环直到终态。
//
// TODO(step2): 实现。
func (r *Runtime) Run(ctx context.Context, st *AgentState) error {
	panic("TODO(step2): 实现 Run —— 见 loop_test.go")
}

// Complete 把状态标为完成并记录最终答案。（已提供）
func (r *Runtime) complete(ctx context.Context, st *AgentState, answer string) error {
	if err := st.Exec.Terminate(StatusCompleted, nil); err != nil {
		return err
	}
	st.FinalAnswer = answer
	st.Messages = append(st.Messages, Message{
		Role: RoleAssistant, Content: answer, CreatedAt: time.Now().UTC(),
	})
	return r.store.Save(ctx, st)
}

// terminate 把状态标为失败/取消并落盘。（已提供）
func (r *Runtime) terminate(ctx context.Context, st *AgentState, status RunStatus, cause error) error {
	if err := st.Exec.Terminate(status, cause); err != nil {
		return err
	}
	if err := r.store.Save(ctx, st); err != nil {
		return err
	}
	return cause
}

// ============================================================
// TODO(step4) —— 崩溃恢复
//
// 目标：让 recovery_test.go 全绿，核心是
//       TestResume_NoDoubleExecution（恢复后工具总执行次数仍为 1）。
//
// 步骤：
//   ① Load 状态；已是终态 → 返回 ErrNotResumable
//   ② 若停在 waiting_tool，先 reconcile 最后一个工具调用：
//        查 ToolExecLog → pending 时按 ToolSpec 的 RecoveryMode 决策
//   ③ 继续 Run
// ============================================================

// Resume 从持久化状态恢复执行。
//
// TODO(step4): 实现。
func (r *Runtime) Resume(ctx context.Context, runID string) error {
	panic("TODO(step4): 实现 Resume —— 见 recovery_test.go")
}
