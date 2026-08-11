package runtime

// StuckDetector 检测停滞循环。
//
// 三种病态（见 04-error-and-recovery.md §5）：
//  1. 完全重复：反复同一工具同一参数
//  2. 交替震荡：A→B→A→B（本 Lab 不要求实现，作为进阶练习）
//  3. 无进展：连续 N 步全部失败
type StuckDetector struct {
	// Window 是检查最近多少步。
	Window int
	// RepeatLimit 是同一 (工具,参数) 在窗口内出现多少次算停滞。
	RepeatLimit int
	// NoProgressLimit 是连续多少步全失败算无进展。
	NoProgressLimit int
}

// NewStuckDetector 返回一组合理的默认阈值。
func NewStuckDetector() *StuckDetector {
	return &StuckDetector{Window: 6, RepeatLimit: 3, NoProgressLimit: 4}
}

// ============================================================
// TODO(step2) —— 你要实现的第 3 块：停滞检测
//
// 目标：让 detector_test.go 全绿。
//
// 实现要点：
//   - 用 CallKey(tc) 生成 (工具名,参数) 指纹做计数
//   - 只看最近 Window 条 Observation，不要全量扫描
//   - 无进展判定：从最新往回看，遇到任何成功的 observation 就算有进展
//
// 边界情况（测试会覆盖）：
//   - Observations 为空 → 不算停滞
//   - RepeatLimit=3 意味着「窗口内已出现 2 次，即将第 3 次」时判定停滞
// ============================================================

// IsStuck 报告即将执行 next 是否构成停滞。
//
// TODO(step2): 实现。
func (d *StuckDetector) IsStuck(st *AgentState, next *ToolCall) bool {
	panic("TODO(step2): 实现 IsStuck —— 见 detector_test.go")
}
