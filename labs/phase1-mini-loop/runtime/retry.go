package runtime

import (
	"math"
	"math/rand"
	"time"
)

// RetryPolicy 是重试策略。
type RetryPolicy struct {
	MaxAttempts int
	BaseDelay   time.Duration
	MaxDelay    time.Duration
	Multiplier  float64
	// Jitter 必须开启：100 个 run 同时被 429，不加抖动会在同一时刻
	// 一起重试，继续 429（惊群）。
	Jitter bool
}

// DefaultPolicies 按错误 Code 给出策略。
var DefaultPolicies = map[string]RetryPolicy{
	"llm.rate_limited": {MaxAttempts: 5, BaseDelay: 2 * time.Second,
		MaxDelay: 60 * time.Second, Multiplier: 2, Jitter: true},
	"llm.timeout": {MaxAttempts: 3, BaseDelay: time.Second,
		MaxDelay: 10 * time.Second, Multiplier: 2, Jitter: true},
	"tool.unavailable": {MaxAttempts: 3, BaseDelay: 500 * time.Millisecond,
		MaxDelay: 5 * time.Second, Multiplier: 2, Jitter: true},
}

// PolicyFor 返回某个错误对应的策略，未命中则给保守默认值。
func PolicyFor(err *RuntimeError) RetryPolicy {
	if err != nil {
		if p, ok := DefaultPolicies[err.Code]; ok {
			return p
		}
	}
	return RetryPolicy{MaxAttempts: 2, BaseDelay: time.Second,
		MaxDelay: 5 * time.Second, Multiplier: 2, Jitter: true}
}

// ============================================================
// TODO(step2) —— 你要实现的第 4 块：退避计算
//
// 目标：让 retry_test.go 全绿。
//
// 公式：delay = BaseDelay * Multiplier^attempt，上限 MaxDelay
// 开启 Jitter 时，在 [50%, 100%] 区间内随机取值。
//
// attempt 从 0 开始计数（第一次重试 attempt=0）。
// ============================================================

// Backoff 计算第 attempt 次重试应等待的时长。
//
// TODO(step2): 实现。
func Backoff(p RetryPolicy, attempt int) time.Duration {
	panic("TODO(step2): 实现 Backoff —— 见 retry_test.go")
}

// 保留 import，避免你实现前 go vet 报未使用。实现后可删。
var _ = math.Pow
var _ = rand.Float64
