package runtime

import "testing"

func TestIsStuck_EmptyHistory(t *testing.T) {
	d := NewStuckDetector()
	st := NewState("run-1", "goal")

	if d.IsStuck(st, mustCall("c1", "echo", `{"m":"hi"}`)) {
		t.Error("empty history should not be stuck")
	}
}

// TestIsStuck_RepeatedIdenticalCall 同一工具同一参数重复到阈值即停滞。
func TestIsStuck_RepeatedIdenticalCall(t *testing.T) {
	d := &StuckDetector{Window: 6, RepeatLimit: 3, NoProgressLimit: 99}
	st := NewState("run-1", "goal")
	call := mustCall("cX", "echo", `{"m":"same"}`)
	key := CallKey(call)

	// 已成功执行过 2 次同样的调用
	for i := 0; i < 2; i++ {
		st.AppendObservation(Observation{ToolCallID: "c", CallKey: key, Output: "ok"})
	}

	if !d.IsStuck(st, call) {
		t.Error("第 3 次重复同一 (工具,参数) 应判定停滞")
	}
}

// TestIsStuck_BelowRepeatLimit 未达阈值不算停滞。
func TestIsStuck_BelowRepeatLimit(t *testing.T) {
	d := &StuckDetector{Window: 6, RepeatLimit: 3, NoProgressLimit: 99}
	st := NewState("run-1", "goal")
	call := mustCall("cX", "echo", `{"m":"same"}`)

	st.AppendObservation(Observation{CallKey: CallKey(call), Output: "ok"})

	if d.IsStuck(st, call) {
		t.Error("仅重复 1 次不应判定停滞")
	}
}

// TestIsStuck_DifferentArgsNotStuck 同工具但参数不同，不算重复。
func TestIsStuck_DifferentArgsNotStuck(t *testing.T) {
	d := &StuckDetector{Window: 6, RepeatLimit: 2, NoProgressLimit: 99}
	st := NewState("run-1", "goal")

	st.AppendObservation(Observation{CallKey: CallKey(mustCall("c1", "echo", `{"m":"a"}`)), Output: "ok"})
	st.AppendObservation(Observation{CallKey: CallKey(mustCall("c2", "echo", `{"m":"b"}`)), Output: "ok"})

	if d.IsStuck(st, mustCall("c3", "echo", `{"m":"c"}`)) {
		t.Error("参数不同不应判定为重复停滞")
	}
}

// TestIsStuck_OutsideWindow 窗口外的历史不计入。
func TestIsStuck_OutsideWindow(t *testing.T) {
	d := &StuckDetector{Window: 2, RepeatLimit: 2, NoProgressLimit: 99}
	st := NewState("run-1", "goal")
	target := mustCall("cX", "echo", `{"m":"same"}`)
	key := CallKey(target)

	// 旧的重复调用（会被窗口挤出）
	st.AppendObservation(Observation{CallKey: key, Output: "ok"})
	// 新的不同调用，把上面那条挤出窗口
	st.AppendObservation(Observation{CallKey: "other:1", Output: "ok"})
	st.AppendObservation(Observation{CallKey: "other:2", Output: "ok"})

	if d.IsStuck(st, target) {
		t.Error("窗口外的重复不应计入")
	}
}

// TestIsStuck_NoProgress 连续 N 步全失败判定为无进展。
func TestIsStuck_NoProgress(t *testing.T) {
	d := &StuckDetector{Window: 10, RepeatLimit: 99, NoProgressLimit: 3}
	st := NewState("run-1", "goal")

	for i := 0; i < 3; i++ {
		st.AppendObservation(Observation{CallKey: "k" + string(rune('a'+i)), Error: "boom"})
	}

	if !d.IsStuck(st, mustCall("c9", "echo", `{"m":"new"}`)) {
		t.Error("连续 3 步全失败应判定无进展停滞")
	}
}

// TestIsStuck_ProgressResets 中间有成功就算有进展。
func TestIsStuck_ProgressResets(t *testing.T) {
	d := &StuckDetector{Window: 10, RepeatLimit: 99, NoProgressLimit: 3}
	st := NewState("run-1", "goal")

	st.AppendObservation(Observation{CallKey: "k1", Error: "boom"})
	st.AppendObservation(Observation{CallKey: "k2", Output: "ok"}) // 成功
	st.AppendObservation(Observation{CallKey: "k3", Error: "boom"})
	st.AppendObservation(Observation{CallKey: "k4", Error: "boom"})

	if d.IsStuck(st, mustCall("c9", "echo", `{"m":"new"}`)) {
		t.Error("最近失败数未达阈值（中间有成功），不应判定停滞")
	}
}
