package runtime

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// MaxObservationBytes 是单次工具输出的上限。超出要截断并标记 Truncated，
// 否则一个返回 10MB 的工具会直接撑爆下一轮的上下文。
const MaxObservationBytes = 8 * 1024

// Executor 执行工具调用，并保证幂等。
type Executor struct {
	registry Registry
	store    Store
	// Timeout 是单次工具调用的超时。
	Timeout time.Duration
}

// NewExecutor 创建执行器。
func NewExecutor(r Registry, s Store) *Executor {
	return &Executor{registry: r, store: s, Timeout: 30 * time.Second}
}

// ============================================================
// TODO(step2) —— 你要实现的第 2 块：幂等工具执行
//
// 目标：让 executor_test.go 全绿，尤其是
//       TestExecute_IdempotentOnReplay（同一 ToolCallID 只真实执行一次）。
//
// 必须遵守的顺序（write-ahead log，见 04-error-and-recovery.md §4）：
//   ① 查 ToolExecLog：已 succeeded → 直接返回旧结果，不再执行
//   ② 写 pending 日志
//   ③ 真正调用工具
//   ④ 写最终结果（succeeded / failed）
//
// 顺序反了（先执行后记录）的后果：崩溃后无法判断工具是否已执行。
// ============================================================

// Execute 执行一次工具调用，返回 Observation。
//
// 注意：本函数**不返回 error**。工具失败要作为 Observation.Error 写回状态，
// 让模型看到失败原因并自纠 —— 这是 Agent Runtime 的核心设计哲学。
//
// TODO(step2): 实现。
func (e *Executor) Execute(ctx context.Context, runID string, tc *ToolCall) Observation {
	panic("TODO(step2): 实现 Execute —— 见 executor_test.go")
}

// ---------- 以下是已提供的辅助函数 ----------

// unknownToolObservation 构造「工具不存在」的观察结果。
//
// 关键：要把可用工具列表一起给模型，它下一轮通常能自纠。
func (e *Executor) unknownToolObservation(tc *ToolCall) Observation {
	var avail string
	if mr, ok := e.registry.(*MapRegistry); ok {
		avail = strings.Join(mr.AvailableNames(), ", ")
	}
	return Observation{
		ToolCallID: tc.ID,
		CallKey:    CallKey(tc),
		Error: fmt.Sprintf("unknown tool %q. available tools: [%s]",
			tc.Name, avail),
	}
}

// truncate 截断过长输出，返回截断后内容与是否被截断。
func truncate(s string) (string, bool) {
	if len(s) <= MaxObservationBytes {
		return s, false
	}
	return s[:MaxObservationBytes] + "\n...[truncated]", true
}

// recoveryDecision 决定 pending 态的工具在恢复时怎么处理。
//
// TODO(step4): step2 可先忽略本函数；step4 做崩溃恢复时再实现。
// 决策依据是 ToolSpec 的声明（见 04-error-and-recovery.md §4）：
//   - Idempotent            → 直接重试
//   - 有副作用但不幂等       → 按 RecoveryMode 决定 Fail / RequireHuman
func (e *Executor) recoveryDecision(spec ToolSpec) RecoveryMode {
	panic("TODO(step4): 实现 recoveryDecision —— 见 recovery_test.go")
}
