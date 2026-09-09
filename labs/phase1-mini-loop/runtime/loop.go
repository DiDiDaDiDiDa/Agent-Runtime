package runtime

import (
	"context"
	"errors"
	"fmt"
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

// goTo 迁到 next；已在目标态则是 no-op。
func (s *ExecState) goTo(next RunStatus) error {
	if s.Status == next {
		return nil
	}
	return s.TransitionTo(next)
}

// ensurePlanning 把任意非终态拉到 planning，供 planner 决策。
func (s *ExecState) ensurePlanning() error {
	switch s.Status {
	case StatusPlanning:
		return nil
	case StatusCreated, StatusExecuting, StatusPaused:
		return s.TransitionTo(StatusPlanning)
	case StatusWaitingTool:
		if err := s.TransitionTo(StatusExecuting); err != nil {
			return err
		}
		return s.TransitionTo(StatusPlanning)
	default:
		return fmt.Errorf("cannot plan from status %s", s.Status)
	}
}

// Run 执行循环直到终态。
func (r *Runtime) Run(ctx context.Context, st *AgentState) error {
	for {
		if err := ctx.Err(); err != nil {
			return r.terminate(ctx, st, StatusCancelled, AsRuntimeError(err))
		}
		if r.cfg.MaxSteps > 0 && st.Exec.Step >= r.cfg.MaxSteps {
			return r.terminate(ctx, st, StatusFailed, ErrStepLimit)
		}
		if r.cfg.MaxTokens > 0 && st.TotalTokens() >= r.cfg.MaxTokens {
			return r.terminate(ctx, st, StatusFailed, ErrTokenLimit)
		}
		if r.Hooks.OnStep != nil {
			r.Hooks.OnStep(st)
		}

		if err := st.Exec.ensurePlanning(); err != nil {
			return err
		}

		snap := st.Snapshot(r.registry.Specs())
		planCtx := ctx
		cancel := func() {}
		if r.cfg.StepTimeout > 0 {
			planCtx, cancel = context.WithTimeout(ctx, r.cfg.StepTimeout)
		}
		decision, usage, err := r.planner.Next(planCtx, snap)
		cancel()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, context.Canceled) {
				return r.terminate(ctx, st, StatusCancelled, AsRuntimeError(err))
			}
			return r.terminate(ctx, st, StatusFailed, AsRuntimeError(err))
		}
		st.AddUsage(usage)

		if decision.IsFinal() {
			// 只有 executing 能进入 completed。
			if err := st.Exec.goTo(StatusExecuting); err != nil {
				return err
			}
			return r.complete(ctx, st, decision.Answer)
		}

		if r.detector.IsStuck(st, decision.ToolCall) {
			return r.terminate(ctx, st, StatusFailed, ErrPoisonLoop)
		}

		if err := st.Exec.goTo(StatusExecuting); err != nil {
			return err
		}
		if err := st.Exec.goTo(StatusWaitingTool); err != nil {
			return err
		}

		obs := r.executor.Execute(ctx, st.Meta.RunID, decision.ToolCall)
		st.AppendObservation(obs)
		st.Exec.Step++

		if r.Hooks.AfterToolBeforeCheckpoint != nil {
			if hookErr := r.Hooks.AfterToolBeforeCheckpoint(st); hookErr != nil {
				return hookErr
			}
		}

		if err := st.Exec.goTo(StatusExecuting); err != nil {
			return err
		}
		if err := r.store.Save(ctx, st); err != nil {
			return err
		}
	}
}

// complete 把状态标为完成并记录最终答案。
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

// terminate 把状态标为失败/取消并落盘。
func (r *Runtime) terminate(ctx context.Context, st *AgentState, status RunStatus, cause error) error {
	if err := st.Exec.Terminate(status, cause); err != nil {
		return err
	}
	if err := r.store.Save(ctx, st); err != nil {
		return err
	}
	return cause
}

// Resume 从持久化状态恢复执行。
func (r *Runtime) Resume(ctx context.Context, runID string) error {
	st, err := r.store.Load(ctx, runID)
	if err != nil {
		return err
	}
	if st.Exec.Status.IsTerminal() {
		return ErrNotResumable
	}
	if st.Exec.Status == StatusWaitingTool {
		if err := r.reconcilePendingTool(ctx, st); err != nil {
			return err
		}
	}
	return r.Run(ctx, st)
}

func (r *Runtime) reconcilePendingTool(ctx context.Context, st *AgentState) error {
	tc := lastToolCall(st)
	if tc == nil {
		return nil
	}
	log, err := r.store.GetToolLog(ctx, st.Meta.RunID, tc.ID)
	if err != nil {
		if errors.Is(err, ErrRunNotFound) {
			return nil
		}
		return err
	}
	switch log.Status {
	case ToolSucceeded, ToolFailed:
		if !hasObservation(st, tc.ID) {
			st.AppendObservation(Observation{
				ToolCallID: tc.ID,
				CallKey:    CallKey(tc),
				Output:     log.Output,
				Error:      log.Error,
			})
			st.Exec.Step++
		}
		if err := st.Exec.goTo(StatusExecuting); err != nil {
			return err
		}
		return r.store.Save(ctx, st)
	case ToolPending:
		tool, ok := r.registry.Get(tc.Name)
		if !ok {
			return fmt.Errorf("pending tool %q not registered", tc.Name)
		}
		switch r.executor.recoveryDecision(tool.Spec()) {
		case RecoveryRetry:
			obs := r.executor.Execute(ctx, st.Meta.RunID, tc)
			if !hasObservation(st, tc.ID) {
				st.AppendObservation(obs)
				st.Exec.Step++
			}
			if err := st.Exec.goTo(StatusExecuting); err != nil {
				return err
			}
			return r.store.Save(ctx, st)
		case RecoveryRequireHuman:
			return fmt.Errorf("tool %q pending with side effect: human confirmation required", tc.Name)
		default:
			return fmt.Errorf("tool %q pending with side effect: refuse to auto-retry", tc.Name)
		}
	}
	return nil
}

func lastToolCall(st *AgentState) *ToolCall {
	for i := len(st.Messages) - 1; i >= 0; i-- {
		m := st.Messages[i]
		if len(m.ToolCalls) > 0 {
			tc := m.ToolCalls[len(m.ToolCalls)-1]
			return &tc
		}
	}
	return nil
}

func hasObservation(st *AgentState, callID string) bool {
	for _, o := range st.Observations {
		if o.ToolCallID == callID {
			return true
		}
	}
	return false
}
