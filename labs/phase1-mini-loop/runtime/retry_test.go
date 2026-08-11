package runtime

import (
	"testing"
	"time"
)

// TestBackoff_ExponentialNoJitter 无抖动时应是精确的指数序列。
func TestBackoff_ExponentialNoJitter(t *testing.T) {
	p := RetryPolicy{MaxAttempts: 5, BaseDelay: time.Second,
		MaxDelay: time.Minute, Multiplier: 2, Jitter: false}

	want := []time.Duration{
		1 * time.Second, // attempt 0
		2 * time.Second, // attempt 1
		4 * time.Second, // attempt 2
		8 * time.Second, // attempt 3
	}
	for i, w := range want {
		if got := Backoff(p, i); got != w {
			t.Errorf("Backoff(attempt=%d) = %v, want %v", i, got, w)
		}
	}
}

// TestBackoff_CapsAtMaxDelay 退避不能超过 MaxDelay。
func TestBackoff_CapsAtMaxDelay(t *testing.T) {
	p := RetryPolicy{BaseDelay: time.Second, MaxDelay: 5 * time.Second,
		Multiplier: 2, Jitter: false}

	if got := Backoff(p, 10); got != 5*time.Second {
		t.Errorf("Backoff(10) = %v, want capped at 5s", got)
	}
}

// TestBackoff_JitterWithinRange 开启抖动时应落在 [50%, 100%] 区间。
//
// Jitter 是必须的：100 个 run 同时被 429，不加抖动会一起重试继续 429。
func TestBackoff_JitterWithinRange(t *testing.T) {
	p := RetryPolicy{BaseDelay: time.Second, MaxDelay: time.Minute,
		Multiplier: 2, Jitter: true}

	base := 4 * time.Second // attempt 2 的无抖动值
	lo, hi := base/2, base

	var sawVariation bool
	var first time.Duration
	for i := 0; i < 200; i++ {
		got := Backoff(p, 2)
		if got < lo || got > hi {
			t.Fatalf("Backoff with jitter = %v, want within [%v, %v]", got, lo, hi)
		}
		if i == 0 {
			first = got
		} else if got != first {
			sawVariation = true
		}
	}
	if !sawVariation {
		t.Error("jitter 开启时多次调用应产生不同值")
	}
}

// TestPolicyFor 按 error code 命中策略，未命中给保守默认值。
func TestPolicyFor(t *testing.T) {
	p := PolicyFor(&RuntimeError{Code: "llm.rate_limited"})
	if p.MaxAttempts != 5 {
		t.Errorf("rate_limited MaxAttempts = %d, want 5", p.MaxAttempts)
	}

	def := PolicyFor(&RuntimeError{Code: "something.unmapped"})
	if def.MaxAttempts != 2 {
		t.Errorf("unmapped MaxAttempts = %d, want conservative 2", def.MaxAttempts)
	}
	if !def.Jitter {
		t.Error("默认策略也必须开启 jitter")
	}
}

// TestRuntimeError_RetryableMatrix 校验可重试性判定。
func TestRuntimeError_RetryableMatrix(t *testing.T) {
	cases := []struct {
		class ErrorClass
		want  bool
	}{
		{ClassTransient, true},
		{ClassTimeout, true},
		{ClassModelOutput, true},
		{ClassSystem, true},
		{ClassDeterministic, false},
		{ClassResourceExhausted, false},
	}
	for _, c := range cases {
		e := &RuntimeError{Class: c.class}
		if got := e.Retryable(); got != c.want {
			t.Errorf("class %s Retryable() = %v, want %v", c.class, got, c.want)
		}
	}
}
