// Command phase1-mini-loop 是 Phase 1 Lab 的 CLI 入口。
//
// 用法：
//
//	# 用 Mock Planner 跑一个 demo（不联网、零成本）
//	go run . -goal "测试目标"
//
//	# 崩溃恢复演示：先跑到中途 kill -9，再 resume
//	go run . -goal "..." -store ./data
//	go run . -resume run-xxx -store ./data
//
// step3 接入真实 LLM 后，加 -planner=claude 切换。
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"
	"time"

	rt "github.com/DiDiDaDiDiDa/agent-runtime/labs/phase1-mini-loop/runtime"
)

func main() {
	var (
		goal      = flag.String("goal", "", "任务目标")
		resumeID  = flag.String("resume", "", "恢复指定 run ID")
		storeDir  = flag.String("store", "", "状态目录（留空则用内存 store）")
		maxSteps  = flag.Int("max-steps", 10, "最大步数")
		maxTokens = flag.Int("max-tokens", 100_000, "token 预算")
	)
	flag.Parse()

	if *goal == "" && *resumeID == "" {
		fmt.Fprintln(os.Stderr, "需要 -goal 或 -resume")
		flag.Usage()
		os.Exit(2)
	}

	// Ctrl-C 触发优雅取消，用于观察 Cancelled 状态
	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	store, err := newStore(*storeDir)
	if err != nil {
		fatal(err)
	}

	cfg := rt.LoopConfig{
		MaxSteps:    *maxSteps,
		MaxTokens:   *maxTokens,
		StepTimeout: 60 * time.Second,
	}

	engine := rt.New(demoPlanner(), demoRegistry(), store, cfg)
	engine.Hooks.OnStep = func(st *rt.AgentState) {
		fmt.Printf("[step %d] status=%s tokens=%d\n",
			st.Exec.Step, st.Exec.Status, st.TotalTokens())
	}

	if *resumeID != "" {
		if err := engine.Resume(ctx, *resumeID); err != nil {
			fatal(err)
		}
		report(mustLoad(ctx, store, *resumeID))
		return
	}

	runID := fmt.Sprintf("run-%d", time.Now().UnixNano())
	st := rt.NewState(runID, *goal)
	if err := store.Save(ctx, st); err != nil {
		fatal(err)
	}
	fmt.Printf("run id: %s\n", runID)

	runErr := engine.Run(ctx, st)
	report(st)
	if runErr != nil {
		fmt.Fprintf(os.Stderr, "\nrun 结束于错误: %v\n", runErr)
		fmt.Fprintf(os.Stderr, "可尝试恢复: go run . -resume %s -store %s\n", runID, *storeDir)
		os.Exit(1)
	}
}

func newStore(dir string) (rt.Store, error) {
	if dir == "" {
		return rt.NewMemStore(), nil
	}
	// TODO(step4): 实现 FileStore 后在此返回它。
	// 提示：Save 要用 tmp 文件 + os.Rename 原子替换，防止写一半崩溃留下损坏 JSON。
	return nil, fmt.Errorf("FileStore 尚未实现 —— 见 05-lab-minimal-runtime.md §5.1（step4 任务）")
}

// demoPlanner 返回一个脚本化的 Mock Planner。
//
// TODO(step3): 增加 -planner=claude 分支，接入真实模型。
func demoPlanner() rt.Planner {
	return &rt.MockPlanner{Script: []rt.Decision{
		{Thought: "先回显一下", ToolCall: &rt.ToolCall{
			ID: "c1", Name: "echo", Arguments: []byte(`{"m":"hello runtime"}`)}},
		{Thought: "算个数", ToolCall: &rt.ToolCall{
			ID: "c2", Name: "calculator", Arguments: []byte(`{"expr":"(23*17+5)/2"}`)}},
		{Answer: "demo 完成：已回显并计算"},
	}}
}

// demoRegistry 注册 demo 用的工具。
//
// TODO(step3): 补上 read_file / write_file，write_file 用于验证幂等与恢复。
func demoRegistry() rt.Registry {
	return rt.NewRegistry(&echoTool{}, &calculatorTool{})
}

func mustLoad(ctx context.Context, s rt.Store, runID string) *rt.AgentState {
	st, err := s.Load(ctx, runID)
	if err != nil {
		fatal(err)
	}
	return st
}

func report(st *rt.AgentState) {
	fmt.Println("\n──── 运行报告 ────")
	fmt.Printf("run id  : %s\n", st.Meta.RunID)
	fmt.Printf("status  : %s\n", st.Exec.Status)
	fmt.Printf("steps   : %d\n", st.Exec.Step)
	fmt.Printf("tokens  : in=%d out=%d\n", st.Meta.TokensIn, st.Meta.TokensOut)
	if st.Exec.LastError != "" {
		fmt.Printf("error   : %s\n", st.Exec.LastError)
	}
	if st.FinalAnswer != "" {
		fmt.Printf("answer  : %s\n", st.FinalAnswer)
	}
	if len(st.Observations) > 0 {
		fmt.Println("\n工具调用轨迹:")
		for i, o := range st.Observations {
			status := "ok"
			if o.Error != "" {
				status = "ERR"
			}
			fmt.Printf("  %d. [%s] %s (%v)\n", i+1, status, o.CallKey, o.Duration)
		}
	}
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "error:", err)
	os.Exit(1)
}
