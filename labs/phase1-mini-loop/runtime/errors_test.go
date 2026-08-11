package runtime

import (
	"context"
	"errors"
	"net"
	"testing"
)

// TestAsRuntimeError_PassesThrough 已是 RuntimeError 时原样返回。
func TestAsRuntimeError_PassesThrough(t *testing.T) {
	orig := &RuntimeError{Class: ClassTransient, Code: "x.y", Message: "m"}

	got := AsRuntimeError(orig)

	if got != orig {
		t.Error("已是 *RuntimeError 应原样返回同一指针")
	}
}

// TestAsRuntimeError_Nil nil 进 nil 出。
func TestAsRuntimeError_Nil(t *testing.T) {
	if got := AsRuntimeError(nil); got != nil {
		t.Errorf("AsRuntimeError(nil) = %v, want nil", got)
	}
}

// TestAsRuntimeError_Wrapped 包装过的 RuntimeError 要能被 errors.As 提取。
func TestAsRuntimeError_Wrapped(t *testing.T) {
	inner := &RuntimeError{Class: ClassTimeout, Code: "tool.timeout"}
	wrapped := errors.Join(errors.New("outer"), inner)

	got := AsRuntimeError(wrapped)

	if got == nil || got.Class != ClassTimeout {
		t.Errorf("should unwrap to the inner timeout error, got %v", got)
	}
}

// TestAsRuntimeError_Classification 裸 error 要被正确分类。
//
// 提示：用 errors.Is 判定标准库哨兵错误，别用字符串匹配。
func TestAsRuntimeError_Classification(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want ErrorClass
	}{
		{"ctx 超时归为 timeout", context.DeadlineExceeded, ClassTimeout},
		{"ctx 取消归为确定性（用户意图，不重试）", context.Canceled, ClassDeterministic},
		{"网络错误归为瞬时", &net.OpError{Op: "dial", Err: errors.New("connection refused")}, ClassTransient},
		{"未知错误归为系统故障", errors.New("something odd"), ClassSystem},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := AsRuntimeError(c.err)
			if got == nil {
				t.Fatal("got nil")
			}
			if got.Class != c.want {
				t.Errorf("class = %s, want %s", got.Class, c.want)
			}
			if got.Cause == nil {
				t.Error("Cause 应保留原始错误，便于排查")
			}
		})
	}
}

// TestNewModelOutputError 模型输出错误默认要喂回模型。
func TestNewModelOutputError(t *testing.T) {
	e := NewModelOutputError("tool.unknown", "工具不存在", nil)

	if !e.FeedToModel {
		t.Error("模型输出错误必须 FeedToModel=true —— 这样模型才能自纠")
	}
	if !e.Retryable() {
		t.Error("模型输出错误应可重试（模型有机会改对）")
	}
}
