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

// Execute 执行一次工具调用，返回 Observation。
//
// 本函数不返回 error。工具失败作为 Observation.Error 写回状态，
// 让模型看到失败原因并自纠。
//
// write-ahead 顺序：
//  1. 查 ToolExecLog：已 succeeded → 直接返回旧结果
//  2. 写 pending 日志
//  3. 真正调用工具
//  4. 写最终结果（succeeded / failed）
func (e *Executor) Execute(ctx context.Context, runID string, tc *ToolCall) Observation {
	obs := Observation{
		ToolCallID: tc.ID,
		CallKey:    CallKey(tc),
	}

	if existing, err := e.store.GetToolLog(ctx, runID, tc.ID); err == nil && existing != nil {
		if existing.Status == ToolSucceeded || existing.Status == ToolFailed {
			obs.Output = existing.Output
			obs.Error = existing.Error
			if existing.FinishedAt != nil {
				obs.Duration = existing.FinishedAt.Sub(existing.StartedAt)
			}
			return obs
		}
	}

	now := time.Now().UTC()
	log := &ToolExecLog{
		RunID:      runID,
		ToolCallID: tc.ID,
		ToolName:   tc.Name,
		Status:     ToolPending,
		StartedAt:  now,
	}
	_ = e.store.PutToolLog(ctx, log)

	tool, ok := e.registry.Get(tc.Name)
	if !ok {
		obs = e.unknownToolObservation(tc)
		e.finishLog(ctx, log, ToolFailed, "", obs.Error)
		return obs
	}

	callCtx := ctx
	cancel := func() {}
	if e.Timeout > 0 {
		callCtx, cancel = context.WithTimeout(ctx, e.Timeout)
	}
	start := time.Now()
	out, err := tool.Invoke(callCtx, tc.Arguments)
	cancel()
	obs.Duration = time.Since(start)

	if err != nil {
		obs.Error = err.Error()
		e.finishLog(ctx, log, ToolFailed, "", obs.Error)
		return obs
	}

	obs.Output, obs.Truncated = truncate(out)
	e.finishLog(ctx, log, ToolSucceeded, obs.Output, "")
	return obs
}

func (e *Executor) finishLog(ctx context.Context, log *ToolExecLog, status ToolExecStatus, output, errMsg string) {
	now := time.Now().UTC()
	log.Status = status
	log.Output = output
	log.Error = errMsg
	log.FinishedAt = &now
	_ = e.store.PutToolLog(ctx, log)
}

// unknownToolObservation 构造「工具不存在」的观察结果。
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
// 决策依据是 ToolSpec 的声明：
//   - Idempotent            → 直接重试
//   - 有副作用但不幂等       → 按 RecoveryMode 决定 Fail / RequireHuman
func (e *Executor) recoveryDecision(spec ToolSpec) RecoveryMode {
	if spec.Idempotent {
		return RecoveryRetry
	}
	return spec.RecoveryMode
}
