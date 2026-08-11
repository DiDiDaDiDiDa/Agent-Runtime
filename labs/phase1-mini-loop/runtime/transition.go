package runtime

// ============================================================
// TODO(step1) —— 你要实现的第 1 块：状态迁移白名单
//
// 目标：让 transition_test.go 全绿。
//
// 三条铁律（见 01-phase1-basics/02-agent-state.md §4）：
//   1. 终态（completed/failed/cancelled）不可迁出
//   2. 任意非终态都能进 failed / cancelled
//   3. 非法迁移返回错误，不静默忽略
//
// 设计要求：把迁移规则写成**数据**（map）而不是散落的 switch，
// 这样规则可以被测试穷举遍历。面试时这是个加分点。
// ============================================================

// allowedTransitions 定义合法迁移。
//
// TODO(step1): 补全这张表。
// 注意：终态不应作为 key 出现 —— 缺失的 key 天然意味着「任何迁移都非法」。
var allowedTransitions = map[RunStatus][]RunStatus{
	// 示例（已给出第一行，照此补全其余）：
	StatusCreated: {StatusPlanning, StatusFailed, StatusCancelled},

	// StatusPlanning:    {...},
	// StatusExecuting:   {...},
	// StatusWaitingTool: {...},
	// StatusPaused:      {...},
}

// CanTransition 报告 from → to 是否合法。
//
// TODO(step1): 实现。
func CanTransition(from, to RunStatus) bool {
	panic("TODO(step1): 实现 CanTransition —— 见 transition_test.go")
}

// TransitionTo 迁移状态并递增版本号。非法迁移返回错误。
//
// TODO(step1): 实现。
// 提示：合法时要做两件事 —— 改 Status、递增 Version。
func (s *ExecState) TransitionTo(next RunStatus) error {
	panic("TODO(step1): 实现 TransitionTo —— 见 transition_test.go")
}

// Terminate 把状态迁移到终态并记录原因。
//
// TODO(step1): 实现。
// 语义要求：
//   - 若已是终态，直接返回 nil（幂等，不报错）
//   - 记录 LastError（若 cause 非 nil）
func (s *ExecState) Terminate(status RunStatus, cause error) error {
	panic("TODO(step1): 实现 Terminate —— 见 transition_test.go")
}
