package runtime

import "testing"

// TestTransition_Exhaustive 穷举所有 (from, to) 组合，与 02-agent-state.md §4
// 的迁移矩阵逐格对照。
//
// 这个测试是「把规则写成数据」的直接收益：规则能被机器穷举验证。
func TestTransition_Exhaustive(t *testing.T) {
	all := []RunStatus{
		StatusCreated, StatusPlanning, StatusExecuting, StatusWaitingTool,
		StatusPaused, StatusCompleted, StatusFailed, StatusCancelled,
	}

	// 期望矩阵：key 是 from，value 是所有合法的 to。
	want := map[RunStatus]map[RunStatus]bool{
		StatusCreated: {
			StatusPlanning: true, StatusFailed: true, StatusCancelled: true,
		},
		StatusPlanning: {
			StatusExecuting: true, StatusPaused: true,
			StatusFailed: true, StatusCancelled: true,
		},
		StatusExecuting: {
			StatusPlanning: true, StatusWaitingTool: true, StatusPaused: true,
			StatusCompleted: true, StatusFailed: true, StatusCancelled: true,
		},
		StatusWaitingTool: {
			StatusExecuting: true, StatusFailed: true, StatusCancelled: true,
		},
		StatusPaused: {
			StatusPlanning: true, StatusExecuting: true,
			StatusFailed: true, StatusCancelled: true,
		},
		// 终态：无任何合法迁移
		StatusCompleted: {},
		StatusFailed:    {},
		StatusCancelled: {},
	}

	for _, from := range all {
		for _, to := range all {
			got := CanTransition(from, to)
			exp := want[from][to]
			if got != exp {
				t.Errorf("CanTransition(%s → %s) = %v, want %v", from, to, got, exp)
			}
		}
	}
}

// TestTransition_TerminalIsAbsorbing 终态不可迁出（铁律 1）。
func TestTransition_TerminalIsAbsorbing(t *testing.T) {
	for _, term := range []RunStatus{StatusCompleted, StatusFailed, StatusCancelled} {
		if !term.IsTerminal() {
			t.Fatalf("%s should be terminal", term)
		}
		for _, to := range []RunStatus{StatusPlanning, StatusExecuting, StatusCompleted} {
			if CanTransition(term, to) {
				t.Errorf("terminal %s should not transition to %s", term, to)
			}
		}
	}
}

// TestTransition_AnyNonTerminalCanFail 任意非终态都能进 failed/cancelled（铁律 2）。
func TestTransition_AnyNonTerminalCanFail(t *testing.T) {
	nonTerminal := []RunStatus{
		StatusCreated, StatusPlanning, StatusExecuting, StatusWaitingTool, StatusPaused,
	}
	for _, s := range nonTerminal {
		if !CanTransition(s, StatusFailed) {
			t.Errorf("%s should be able to fail", s)
		}
		if !CanTransition(s, StatusCancelled) {
			t.Errorf("%s should be able to cancel", s)
		}
	}
}

// TestTransitionTo_BumpsVersion 合法迁移要递增版本号。
func TestTransitionTo_BumpsVersion(t *testing.T) {
	st := &ExecState{Status: StatusCreated, Version: 1}

	if err := st.TransitionTo(StatusPlanning); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if st.Status != StatusPlanning {
		t.Errorf("status = %s, want planning", st.Status)
	}
	if st.Version != 2 {
		t.Errorf("version = %d, want 2", st.Version)
	}
}

// TestTransitionTo_RejectsIllegal 非法迁移必须返回错误，且不改变状态（铁律 3）。
func TestTransitionTo_RejectsIllegal(t *testing.T) {
	st := &ExecState{Status: StatusCreated, Version: 1}

	err := st.TransitionTo(StatusCompleted) // created → completed 非法
	if err == nil {
		t.Fatal("expected error for illegal transition created → completed")
	}
	if st.Status != StatusCreated {
		t.Errorf("status changed to %s on illegal transition", st.Status)
	}
	if st.Version != 1 {
		t.Errorf("version bumped to %d on illegal transition", st.Version)
	}
}

// TestTerminate_Idempotent 已是终态时再 Terminate 返回 nil（幂等）。
//
// 语义理由：调用方的意图是「让它停下」，已停下时报错只会让调用方困惑。
func TestTerminate_Idempotent(t *testing.T) {
	st := &ExecState{Status: StatusCreated, Version: 1}
	if err := st.Terminate(StatusFailed, ErrStepLimit); err != nil {
		t.Fatalf("first terminate: %v", err)
	}
	if st.Status != StatusFailed {
		t.Fatalf("status = %s, want failed", st.Status)
	}
	if st.LastError == "" {
		t.Error("LastError should record the cause")
	}

	verBefore := st.Version
	if err := st.Terminate(StatusCancelled, nil); err != nil {
		t.Errorf("second terminate should be nil, got %v", err)
	}
	if st.Status != StatusFailed {
		t.Errorf("status should stay failed, got %s", st.Status)
	}
	if st.Version != verBefore {
		t.Error("version should not bump on no-op terminate")
	}
}
