package runtime

import "fmt"

// ============================================================
// 状态迁移白名单
//
// 三条铁律（见 01-phase1-basics/02-agent-state.md §4）：
//   1. 终态（completed/failed/cancelled）不可迁出
//   2. 任意非终态都能进 failed / cancelled
//   3. 非法迁移返回错误，不静默忽略
//
// 规则写成数据（map）而不是散落的 switch，便于测试穷举遍历。
// ============================================================

// allowedTransitions 定义合法迁移。
// 终态不作为 key 出现 —— 缺失的 key 天然意味着「任何迁移都非法」。
var allowedTransitions = map[RunStatus][]RunStatus{
	StatusCreated:     {StatusPlanning, StatusFailed, StatusCancelled},
	StatusPlanning:    {StatusExecuting, StatusPaused, StatusFailed, StatusCancelled},
	StatusExecuting:   {StatusPlanning, StatusWaitingTool, StatusPaused, StatusCompleted, StatusFailed, StatusCancelled},
	StatusWaitingTool: {StatusExecuting, StatusFailed, StatusCancelled},
	StatusPaused:      {StatusPlanning, StatusExecuting, StatusFailed, StatusCancelled},
}

// CanTransition 报告 from → to 是否合法。
func CanTransition(from, to RunStatus) bool {
	allowed, ok := allowedTransitions[from]
	if !ok {
		return false
	}
	for _, s := range allowed {
		if s == to {
			return true
		}
	}
	return false
}

// TransitionTo 迁移状态并递增版本号。非法迁移返回错误，不改状态。
func (s *ExecState) TransitionTo(next RunStatus) error {
	if !CanTransition(s.Status, next) {
		return fmt.Errorf("illegal transition %s → %s", s.Status, next)
	}
	s.Status = next
	s.Version++
	return nil
}

// Terminate 把状态强制迁到终态并记录原因。
//
// 与 TransitionTo 不同：任意非终态都可以被 Terminate 停掉（含 created → completed）。
// 已是终态时直接返回 nil（幂等）：调用方意图是「让它停下」，已停下时报错只会添乱。
func (s *ExecState) Terminate(status RunStatus, cause error) error {
	if s.Status.IsTerminal() {
		return nil
	}
	if !status.IsTerminal() {
		return fmt.Errorf("terminate requires terminal status, got %s", status)
	}
	if cause != nil {
		s.LastError = cause.Error()
	}
	s.Status = status
	s.Version++
	return nil
}
