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

// IsStuck 报告即将执行 next 是否构成停滞。
//
// RepeatLimit=3 意味着「窗口内已出现 2 次，即将第 3 次」时判定停滞。
func (d *StuckDetector) IsStuck(st *AgentState, next *ToolCall) bool {
	if st == nil || len(st.Observations) == 0 {
		return false
	}
	obs := st.Observations
	if d.Window > 0 && len(obs) > d.Window {
		obs = obs[len(obs)-d.Window:]
	}

	if next != nil && d.RepeatLimit > 0 {
		key := CallKey(next)
		n := 0
		for _, o := range obs {
			if o.CallKey == key {
				n++
			}
		}
		// 已出现 RepeatLimit-1 次，即将第 RepeatLimit 次
		if n+1 >= d.RepeatLimit {
			return true
		}
	}

	if d.NoProgressLimit > 0 {
		failStreak := 0
		for i := len(obs) - 1; i >= 0; i-- {
			if obs[i].Error != "" {
				failStreak++
				if failStreak >= d.NoProgressLimit {
					return true
				}
				continue
			}
			break
		}
	}
	return false
}
