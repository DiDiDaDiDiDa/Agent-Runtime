# Lab：手写最小 Agent Runtime

> 目标：**不用任何 Agent 框架**，用标准库 + 一个 HTTP client 写出可跑、可恢复的 Runtime。

## 0. 为什么不用框架

面试官问「你怎么理解 Agent Runtime」，两种回答：

- ❌「我用 LangGraph 定义节点和边，它会帮我管状态」→ 你是框架使用者
- ✅「我实现过 loop 调度、状态持久化、幂等恢复，踩过 XX 坑」→ 你是 Runtime 工程师

香港那些 AI Infra 岗位招的是第二种。**框架会换，原理不会。**

## 1. 项目结构

```text
labs/phase1-mini-loop/
├── go.mod
├── main.go              # 入口 + CLI
├── runtime/
│   ├── state.go         # AgentState 三层模型
│   ├── transition.go    # 状态迁移白名单
│   ├── loop.go          # 核心循环
│   ├── planner.go       # Planner 接口 + Mock + 真实实现
│   ├── tool.go          # Tool 注册表 + 执行器 + 幂等层
│   ├── errors.go        # 错误分类
│   ├── retry.go         # 退避重试
│   ├── detector.go      # 停滞检测
│   └── store.go         # Store 接口 + Memory + 文件实现
└── runtime/*_test.go
```

**分包原则**：`runtime` 包不 import 任何 LLM SDK。
LLM 调用通过 `Planner` 接口注入——这样单测可以完全不联网。

## 2. Step 1：接口与状态（约 1h）

先定义抽象，不写实现。四个核心接口：

```go
// planner.go —— 决定下一步做什么
type Planner interface {
    Next(ctx context.Context, st *AgentState) (*Decision, Usage, error)
}

type Decision struct {
    Thought   string
    ToolCall  *ToolCall // nil 表示要给最终答案
    Answer    string
}

func (d *Decision) IsFinal() bool { return d.ToolCall == nil }
```

```go
// tool.go —— 执行副作用
type Tool interface {
    Spec() ToolSpec
    Invoke(ctx context.Context, args json.RawMessage) (string, error)
}

type Registry interface {
    Register(t Tool) error
    Get(name string) (Tool, bool)
    Specs() []ToolSpec // 给 LLM 看的工具描述
}
```

```go
// store.go —— 持久化
type Store interface {
    Save(ctx context.Context, st *AgentState) error
    Load(ctx context.Context, runID string) (*AgentState, error)
    GetToolLog(ctx context.Context, runID, callID string) (*ToolExecLog, error)
    PutToolLog(ctx context.Context, log *ToolExecLog) error
}
```

### 验收标准

- [ ] `go build ./...` 通过
- [ ] 状态迁移穷举测试通过（遍历所有 from×to 组合）
- [ ] 未写任何 LLM 相关代码

## 3. Step 2：Mock Loop（约 1h）

**先用 Mock Planner 跑通循环，不烧一分钱 token。**

```go
// planner_mock.go
type MockPlanner struct {
    script []Decision // 预设脚本
    idx    int
}

func (m *MockPlanner) Next(ctx context.Context, st *AgentState) (*Decision, Usage, error) {
    if m.idx >= len(m.script) {
        return &Decision{Answer: "done"}, Usage{}, nil
    }
    d := m.script[m.idx]
    m.idx++
    return &d, Usage{In: 100, Out: 50}, nil
}
```

配套三个 Mock Tool：

```go
// 1. 正常工具
type EchoTool struct{}
// 2. 总是失败（测重试）
type FlakyTool struct{ failCount int }
// 3. 慢工具（测超时）
type SlowTool struct{ delay time.Duration }
```

### 必须跑通的五个场景

| 场景 | Mock 配置 | 期望结果 |
|------|----------|---------|
| Happy path | 2 次 tool call → final | Completed，step=3 |
| 步数超限 | 永远返回 tool call | Failed(StepLimit) |
| 工具失败可重试 | FlakyTool 失败 2 次后成功 | Completed |
| 工具持续失败 | FlakyTool 永远失败 | 错误写回 observation，模型可见 |
| 停滞循环 | 永远返回同一 tool call | Failed(PoisonLoop) |

```go
func TestLoop_HappyPath(t *testing.T) {
    planner := &MockPlanner{script: []Decision{
        {ToolCall: &ToolCall{ID: "c1", Name: "echo", Arguments: []byte(`{"m":"hi"}`)}},
        {ToolCall: &ToolCall{ID: "c2", Name: "echo", Arguments: []byte(`{"m":"yo"}`)}},
        {Answer: "全部完成"},
    }}
    rt := New(planner, testRegistry(), NewMemStore())
    st := NewState("run-1", "测试目标")

    err := rt.Run(context.Background(), st, LoopConfig{MaxSteps: 10, MaxTokens: 100000})

    require.NoError(t, err)
    require.Equal(t, StatusCompleted, st.Exec.Status)
    require.Equal(t, "全部完成", st.FinalAnswer)
    require.Len(t, st.Observations, 2)
}
```

### 验收标准

- [ ] 五个场景测试全绿
- [ ] `go test -race ./...` 无数据竞争
- [ ] 全程零网络调用（可断网跑测试）

**这一步最重要**：Mock 驱动让你专注 Runtime 逻辑本身，而不是被 LLM 输出的随机性干扰。

## 4. Step 3：接真实 LLM（约 1.5h）

现在换上真实 Planner。用 tool use API，**不要用文本解析**。

```go
type ClaudePlanner struct {
    client   *http.Client
    apiKey   string
    model    string
    registry Registry
}

func (p *ClaudePlanner) Next(ctx context.Context, st *AgentState) (*Decision, Usage, error) {
    req := anthropicRequest{
        Model:     p.model,
        MaxTokens: 4096,
        System:    buildSystemPrompt(st.Goal),
        Messages:  toAPIMessages(st),   // 状态 → API 消息格式
        Tools:     toAPITools(p.registry.Specs()), // 工具 schema
    }
    resp, err := p.call(ctx, req)
    if err != nil {
        return nil, Usage{}, classify(err) // 转成 RuntimeError
    }
    return parseDecision(resp) // 从 content blocks 提取 tool_use
}
```

### 三个真实工具

| 工具 | 幂等性 | 用途 |
|------|:------:|------|
| `calculator` | ✅ 纯函数 | 最简单，验证链路 |
| `read_file` | ✅ 只读 | 验证参数校验 |
| `write_file` | ❌ 有副作用 | 验证幂等层与恢复策略 |

`write_file` 是关键——它让你必须面对幂等问题，而不是纸上谈兵。

### 状态 → API 消息的转换（易错点）

```go
func toAPIMessages(st *AgentState) []apiMessage {
    var out []apiMessage
    for _, m := range st.Messages {
        switch m.Role {
        case "assistant":
            // assistant 的 tool_calls 要转成 tool_use block
        case "tool":
            // tool 结果要转成 tool_result block，且 tool_use_id 必须对上
        }
    }
    return out
}
```

**最常踩的坑**：`tool_result` 的 `tool_use_id` 与 `tool_use` 的 `id` 不匹配 → API 报 400。
这也是为什么 `ToolCall.ID` 要原样保存，不能自己重新生成。

### 验收标准

- [ ] 能完成真实任务：「计算 (23×17+5)/2，把结果写入 result.txt」
- [ ] 观察到 LLM 至少 2 轮 tool call
- [ ] 故意给错工具名（改 registry），验证模型能自纠
- [ ] 打印每步 token 消耗与累计成本

## 5. Step 4：崩溃恢复（约 1.5h）—— Lab 的高潮

这一步做完，你才真正拥有一个 **Runtime**。

### 5.1 实现文件 Store

```go
type FileStore struct{ dir string }

func (s *FileStore) Save(ctx context.Context, st *AgentState) error {
    b, _ := json.MarshalIndent(st, "", "  ")
    tmp := filepath.Join(s.dir, st.Meta.RunID+".tmp")
    final := filepath.Join(s.dir, st.Meta.RunID+".json")
    if err := os.WriteFile(tmp, b, 0o600); err != nil {
        return err
    }
    return os.Rename(tmp, final) // 原子替换，防写一半崩溃
}
```

**注意 `tmp` + `rename`**：直接写目标文件时崩溃会留下损坏的 JSON。
原子替换是文件持久化的基本纪律（和 etcd/DB 的 WAL 同理）。

### 5.2 注入崩溃

```go
// 在 loop 里加一个测试钩子
type Runtime struct {
    // ...
    crashAt int // 测试用：第 N 步后 panic
}

// 或者更真实：用 CLI 手动 kill
// $ go run . --run-id=r1 --goal="..." &
// $ kill -9 <pid>   # 在第 3 步时杀掉
```

### 5.3 实现 Resume

```go
func (r *Runtime) Resume(ctx context.Context, runID string) error {
    st, err := r.store.Load(ctx, runID)
    if err != nil {
        return err
    }
    if st.Exec.Status.IsTerminal() {
        return fmt.Errorf("run %s already %s", runID, st.Exec.Status)
    }
    // 关键：检查最后一步的工具是否执行过
    if st.Exec.Status == StatusWaitingTool {
        if err := r.reconcileLastTool(ctx, st); err != nil {
            return err
        }
    }
    return r.Run(ctx, st, r.cfg) // 从当前状态继续
}
```

### 5.4 三个必须验证的恢复场景

| 场景 | 崩溃时机 | 期望行为 |
|------|---------|---------|
| A | LLM 调用前 | 直接重跑该步（无副作用） |
| B | 工具执行后、checkpoint 前 | **不重复执行**，读 ToolExecLog 拿旧结果 |
| C | 不幂等工具的 pending 态 | 拒绝自动恢复，报告需人工确认 |

场景 B 是核心验证：

```go
func TestResume_NoDoubleExecution(t *testing.T) {
    counter := &CountingTool{} // 记录被调用次数
    // 第 1 次运行：在工具执行后崩溃
    rt1 := New(planner, regWith(counter), store)
    rt1.crashAfterTool = true
    _ = rt1.Run(ctx, st, cfg) // panic recovered

    require.Equal(t, 1, counter.Calls)

    // 恢复运行
    rt2 := New(planner, regWith(counter), store)
    _ = rt2.Resume(ctx, "run-1")

    // 关键断言：工具总共只执行了 1 次
    require.Equal(t, 1, counter.Calls)
}
```

### 验收标准

- [ ] 手动 `kill -9` 后 `--resume` 能继续跑完
- [ ] `TestResume_NoDoubleExecution` 通过
- [ ] 不幂等工具的 pending 态被正确拒绝
- [ ] 恢复后 token 计数是累加的，不是重置的

## 6. Lab 完成后的产出物

这个 Lab 不只是练习，它是**面试作品集**：

```text
README.md 要写清：
├── 架构图（Runtime / Planner / Tool / Store 四层）
├── 设计决策及理由（为什么 Planner 是接口、为什么先写 pending）
├── 已实现的失败模式覆盖表
├── 演示：kill -9 后恢复的终端录屏或日志
└── 已知局限与下一步（引出 Phase 2/3）
```

**「已知局限」这节最能体现工程成熟度**——诚实列出没做的部分（context 压缩、
并行 tool、分布式调度），比假装完美强得多。

## 7. 常见卡点

| 卡点 | 原因 | 解法 |
|------|------|------|
| API 报 400 tool_use_id | ID 没原样透传 | 检查 `toAPIMessages` |
| 模型不调工具直接答 | 工具 description 太模糊 | 写清楚「何时该用这个工具」 |
| 恢复后模型重复上一步 | observation 没写回 state | 检查 checkpoint 时机 |
| 测试偶发失败 | Mock 有共享状态 | 每个测试新建 Mock 实例 |
| token 计数不准 | 只算了输出没算输入 | 用 API 返回的 usage 而非自己估 |

## 8. 本节自检

- [ ] 能不看笔记说出四个核心接口及各自职责
- [ ] 能解释为什么 Mock 先行
- [ ] 能解释 tmp+rename 的必要性
- [ ] 能演示 kill -9 后恢复且工具不重复执行
- [ ] 能对着自己的代码讲 15 分钟设计决策
