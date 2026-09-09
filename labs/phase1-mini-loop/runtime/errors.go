package runtime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"time"
)

// ErrorClass 是失败分类。分类决定策略 —— 不分类的重试一定是错的。
type ErrorClass int

const (
	ClassUnknown ErrorClass = iota
	// ClassTransient 瞬时故障：LLM 429、Tool 503、网络抖动。退避重试。
	ClassTransient
	// ClassTimeout 超时：重试但需幂等保证。
	ClassTimeout
	// ClassModelOutput 模型输出错误：工具名不存在、参数 schema 不符。
	// 这是 Agent 独有的失败模式 —— 要把错误喂回模型让它自纠。
	ClassModelOutput
	// ClassDeterministic 确定性错误：参数非法、鉴权失败。重试无意义。
	ClassDeterministic
	// ClassResourceExhausted 资源耗尽：token/步数超限。终止。
	ClassResourceExhausted
	// ClassSystem 系统故障：进程崩溃、DB 不可用。checkpoint 恢复。
	ClassSystem
)

func (c ErrorClass) String() string {
	switch c {
	case ClassTransient:
		return "transient"
	case ClassTimeout:
		return "timeout"
	case ClassModelOutput:
		return "model_output"
	case ClassDeterministic:
		return "deterministic"
	case ClassResourceExhausted:
		return "resource_exhausted"
	case ClassSystem:
		return "system"
	}
	return "unknown"
}

// RuntimeError 是带分类的运行时错误。
//
// Retryable 与 FeedToModel 是两个独立维度：
//   - LLM 429      → Retryable ✅, FeedToModel ❌（Runtime 自己退避）
//   - 鉴权失败      → Retryable ❌, FeedToModel ✅（模型应告知用户无权限）
//   - 工具名不存在  → Retryable ✅, FeedToModel ✅
//   - token 超限    → 两者都 ❌
type RuntimeError struct {
	Class   ErrorClass
	Code    string
	Message string
	Cause   error

	// FeedToModel 表示该错误应作为 Observation 写回状态，供模型自纠。
	FeedToModel bool
	// RetryAfter 是建议的重试等待时间（如 HTTP 429 的 Retry-After）。
	RetryAfter time.Duration
}

func (e *RuntimeError) Error() string {
	if e.Cause != nil {
		return fmt.Sprintf("%s(%s): %s: %v", e.Code, e.Class, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s(%s): %s", e.Code, e.Class, e.Message)
}

func (e *RuntimeError) Unwrap() error { return e.Cause }

// Retryable 报告该错误是否值得重试。
func (e *RuntimeError) Retryable() bool {
	switch e.Class {
	case ClassTransient, ClassTimeout, ClassModelOutput, ClassSystem:
		return true
	}
	return false
}

// 预定义的终止原因。
var (
	ErrStepLimit  = &RuntimeError{Class: ClassResourceExhausted, Code: "limit.steps", Message: "达到最大步数"}
	ErrTokenLimit = &RuntimeError{Class: ClassResourceExhausted, Code: "limit.tokens", Message: "达到 token 预算上限"}
	ErrPoisonLoop = &RuntimeError{Class: ClassResourceExhausted, Code: "loop.stuck", Message: "检测到停滞循环"}
	ErrCancelled  = &RuntimeError{Class: ClassDeterministic, Code: "run.cancelled", Message: "已取消"}

	ErrUnknownTool     = errors.New("unknown tool")
	ErrVersionConflict = errors.New("version conflict")
	ErrRunNotFound     = errors.New("run not found")
	ErrNotResumable    = errors.New("run is not resumable")
)

// NewModelOutputError 构造一个「模型输出错误」，默认喂回模型。
func NewModelOutputError(code, msg string, cause error) *RuntimeError {
	return &RuntimeError{
		Class: ClassModelOutput, Code: code, Message: msg,
		Cause: cause, FeedToModel: true,
	}
}

// AsRuntimeError 尽力把任意 error 转成 *RuntimeError。
//
// TODO(step1): 这是你要实现的第一个函数之一。
// 见 errors_test.go 里的用例：需要按 error 内容/类型判定 Class。
// 提示：用 errors.Is / errors.As 而非字符串匹配（除了兜底分支）。
func AsRuntimeError(err error) *RuntimeError {
	if err == nil {
		return nil
	}
	var re *RuntimeError
	if errors.As(err, &re) {
		return re
	}
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return &RuntimeError{Class: ClassTimeout, Code: "ctx.deadline", Message: err.Error(), Cause: err}
	case errors.Is(err, context.Canceled):
		return &RuntimeError{Class: ClassDeterministic, Code: "ctx.canceled", Message: err.Error(), Cause: err}
	}
	var op *net.OpError
	if errors.As(err, &op) {
		return &RuntimeError{Class: ClassTransient, Code: "net.op", Message: err.Error(), Cause: err}
	}
	return &RuntimeError{Class: ClassSystem, Code: "system.unknown", Message: err.Error(), Cause: err}
}
