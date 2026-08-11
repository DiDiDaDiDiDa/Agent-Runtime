# 异常路径与恢复

> Happy path 谁都会写。**Runtime 的工程价值 90% 在这一章。**

## 1. 失败分类学（先分类，再谈策略）

不做分类的重试策略一定是错的——把「参数非法」重试 3 次纯属浪费。

| 类别 | 典型 | 可重试 | 处理方式 |
|------|------|:------:|---------|
| **瞬时故障** | LLM 429、Tool 503、网络抖动 | ✅ | 指数退避重试 |
| **超时** | LLM 响应慢、Tool 卡住 | ⚠️ | 重试但需幂等保证 |
| **模型输出错误** | 工具名不存在、参数 schema 不符 | ✅ | **把错误喂回模型**让它改 |
| **确定性错误** | 参数非法、鉴权失败、资源不存在 | ❌ | 直接失败，重试无意义 |
| **资源耗尽** | token 超预算、步数超限 | ❌ | 终止并告知用户 |
| **系统故障** | 进程崩溃、DB 不可用 | ✅ | checkpoint 恢复 |

### 第三类最特殊：模型输出错误

这是 Agent 独有的失败模式，传统系统没有。

```text
LLM 返回: {"name": "weather_qeury", "args": {"city": "上海"}}
                        ^^^^^ 拼错了

❌ 错误做法：Runtime 直接 return error → run 失败
✅ 正确做法：把错误作为 Observation 写回，让模型自纠

Observation: {"error": "unknown tool 'weather_qeury'.
              Available: weather_query, search, calculator"}
              ↓
下一轮 LLM: {"name": "weather_query", ...}  ← 自己改对了
```

**这是 Agent Runtime 的核心设计哲学**：模型是会犯错的组件，Runtime 要提供
**可纠正的反馈回路**，而不是遇错即崩。

面试时讲这一点，比讲十个框架 API 都有价值。

## 2. 错误类型的 Go 建模

```go
type ErrorClass int

const (
    ClassTransient ErrorClass = iota // 重试
    ClassTimeout                     // 重试 + 需幂等
    ClassModelOutput                 // 反馈给模型
    ClassDeterministic               // 直接失败
    ClassResourceExhausted           // 终止
    ClassSystem                      // checkpoint 恢复
)

type RuntimeError struct {
    Class   ErrorClass
    Code    string // "llm.rate_limited" / "tool.unknown" ...
    Message string
    Cause   error
    // 是否应该把这个错误告诉模型
    FeedToModel bool
    // 建议重试等待时间（如 429 的 Retry-After）
    RetryAfter time.Duration
}

func (e *RuntimeError) Retryable() bool {
    switch e.Class {
    case ClassTransient, ClassTimeout, ClassModelOutput, ClassSystem:
        return true
    }
    return false
}
```

关键字段是 `FeedToModel`：区分「Runtime 自己处理」与「交给模型处理」。

| 错误 | Retryable | FeedToModel | 说明 |
|------|:---------:|:-----------:|------|
| LLM 429 | ✅ | ❌ | Runtime 退避重试，模型不需要知道 |
| Tool 未知 | ✅ | ✅ | 模型需知道以便改用正确工具 |
| Tool 参数 schema 错 | ✅ | ✅ | 模型需知道正确 schema |
| Tool 5xx | ✅ | ✅ | 模型可决定换工具或告知用户 |
| 鉴权失败 | ❌ | ✅ | 模型应告知用户「无权限」而非重试 |
| token 超限 | ❌ | ❌ | Runtime 直接终止 |

## 3. 重试策略矩阵

```go
type RetryPolicy struct {
    MaxAttempts int
    BaseDelay   time.Duration
    MaxDelay    time.Duration
    Multiplier  float64
    Jitter      bool // 必须开，防惊群
}

var policies = map[string]RetryPolicy{
    "llm.rate_limited": {MaxAttempts: 5, BaseDelay: 2 * time.Second,
                         MaxDelay: 60 * time.Second, Multiplier: 2, Jitter: true},
    "llm.timeout":      {MaxAttempts: 3, BaseDelay: 1 * time.Second,
                         MaxDelay: 10 * time.Second, Multiplier: 2, Jitter: true},
    "tool.unavailable": {MaxAttempts: 3, BaseDelay: 500 * time.Millisecond,
                         MaxDelay: 5 * time.Second, Multiplier: 2, Jitter: true},
    "tool.timeout":     {MaxAttempts: 2, BaseDelay: 1 * time.Second,
                         MaxDelay: 5 * time.Second, Multiplier: 2, Jitter: true},
}
```

### 三个必须注意的点

1. **Jitter 必开**：100 个 run 同时被 429，不加抖动会在同一时刻一起重试，继续 429
2. **尊重 Retry-After**：LLM API 返回的 `Retry-After` header 优先于自己算的退避
3. **重试预算**：单个 run 的总重试次数要有上限，否则 5 步 × 每步 5 次 = 25 次调用

```go
// 退避计算含抖动
func backoff(p RetryPolicy, attempt int) time.Duration {
    d := float64(p.BaseDelay) * math.Pow(p.Multiplier, float64(attempt))
    if d > float64(p.MaxDelay) {
        d = float64(p.MaxDelay)
    }
    if p.Jitter {
        d *= 0.5 + rand.Float64()*0.5 // 取 50%~100%
    }
    return time.Duration(d)
}
```

## 4. 幂等：能不能恢复的前提

### 问题场景

```text
Step 5: 调用 transfer_money(to="张三", amount=1000)
        ↓ 工具执行成功，钱转了
        ↓ 但写 checkpoint 时进程崩溃
        ↓
恢复后重跑 Step 5 → 又转了 1000 元
```

**不做幂等的「自动恢复」= 自动重复副作用。** 这是生产事故级别的问题。

### 解法：Tool 执行日志 + 幂等键

```go
type ToolExecLog struct {
    RunID      string
    ToolCallID string // LLM 生成的唯一 ID，天然幂等键
    Status     string // pending / succeeded / failed
    Output     string
    StartedAt  time.Time
    FinishedAt *time.Time
}

func (e *Executor) Execute(ctx context.Context, runID string, tc ToolCall) Observation {
    // ① 先查是否已执行过
    if log, err := e.store.GetToolLog(ctx, runID, tc.ID); err == nil {
        switch log.Status {
        case "succeeded":
            return Observation{ToolCallID: tc.ID, Output: log.Output} // 直接返回旧结果
        case "pending":
            // 上次执行到一半崩了 —— 状态不明，见下方决策表
            return e.handleUnknown(ctx, log, tc)
        }
    }

    // ② 先写 pending（write-ahead），再执行
    e.store.PutToolLog(ctx, &ToolExecLog{
        RunID: runID, ToolCallID: tc.ID, Status: "pending", StartedAt: time.Now(),
    })

    out, err := e.tools.Invoke(ctx, tc)

    // ③ 写最终结果
    e.store.UpdateToolLog(ctx, runID, tc.ID, statusOf(err), out)
    return Observation{ToolCallID: tc.ID, Output: out, Error: errStr(err)}
}
```

关键顺序：**先写 pending，再执行工具**（write-ahead log 思路）。
反过来的话，崩溃后完全不知道工具有没有执行过。

### pending 状态的处理决策

崩溃时状态是 `pending`，工具**可能执行了也可能没执行**。怎么办？

| 工具性质 | 处理 | 例子 |
|---------|------|------|
| 只读 / 幂等 | 直接重试 | 查天气、搜索、读文件 |
| 写但支持幂等键 | 带同一幂等键重试 | 支付 API（传 idempotency_key） |
| 写且不幂等 | **不能重试**，转人工或标记失败 | 发邮件、旧版转账接口 |

所以工具注册时必须声明性质：

```go
type ToolSpec struct {
    Name        string
    Idempotent  bool // 能否安全重试
    HasSideEffect bool
    // 不幂等的写操作，恢复时的兜底策略
    RecoveryMode RecoveryMode // Retry / Fail / RequireHuman
}
```

**面试金句**：「Tool 是否幂等不是 Runtime 能猜的，必须由工具**声明**。
Runtime 的责任是根据声明选择正确的恢复策略。」

## 5. 死循环与停滞检测

模型可能陷入三种病态循环：

| 病态 | 表现 | 检测 |
|------|------|------|
| 完全重复 | 反复同一工具同一参数 | `(name, argsHash)` 窗口计数 |
| 交替震荡 | A→B→A→B 反复 | 检测调用序列周期性 |
| 无进展 | 每步都换参数但都失败 | 连续 N 步无成功 observation |

```go
type StuckDetector struct {
    window       int // 检查最近 N 步
    repeatLimit  int // 同一调用重复上限
    noProgressLimit int
}

func (d *StuckDetector) IsStuck(st *AgentState, next ToolCall) bool {
    key := next.Name + ":" + hashArgs(next.Arguments)

    // ① 完全重复检测
    count := 0
    start := max(0, len(st.Observations)-d.window)
    for _, o := range st.Observations[start:] {
        if o.CallKey == key {
            count++
        }
    }
    if count >= d.repeatLimit {
        return true
    }

    // ② 无进展检测：连续 N 步全失败
    fails := 0
    for i := len(st.Observations) - 1; i >= 0 && fails < d.noProgressLimit; i-- {
        if st.Observations[i].Error == "" {
            return false // 有成功的，算有进展
        }
        fails++
    }
    return fails >= d.noProgressLimit
}
```

停滞后的处理，按优先级：

1. **提示模型**：注入 system message「你已重复调用 X 三次，请换方法或告知用户无法完成」
2. **换策略**：切到更强模型 / 换 Planner 拓扑
3. **终止**：标记 `Failed(PoisonLoop)`，返回已有的部分结果

只做第 3 步太粗暴——先试第 1 步，很多时候模型被提示后能自己跳出来。

## 6. 熔断与降级

### 工具级熔断

某个 Tool 连续失败率过高，不该让每个 run 都去撞它。

```text
Closed（正常） ──失败率>50%──► Open（快速失败）
      ▲                            │
      └────试探成功──── HalfOpen ◄──┘ 冷却 30s 后
```

熔断打开后，Tool 调用直接返回错误 Observation：
`{"error": "tool temporarily unavailable, try another approach"}`
→ 让模型换路，而不是让整个 run 挂掉。

### LLM 降级链

```text
主模型（Claude Sonnet）
   ↓ 429 / 超时 / 熔断
备用模型（GPT-4o）
   ↓ 仍失败
小模型（Haiku）+ 简化 prompt
   ↓ 仍失败
返回部分结果 + 明确告知降级
```

你做 AI Gateway 的经验在这里**直接复用**——这就是 Gateway 的 fallback 链，
只是消费方从「用户请求」变成了「Agent Runtime」。

## 7. 部分成功（Partial Success）

Agent 跑了 20 步，第 21 步不可恢复失败。前 20 步的成果**不能丢**。

```go
type RunResult struct {
    Status       RunStatus
    FinalAnswer  string   // 可能为空
    PartialWork  []string // 已完成的中间成果
    FailureCode  string
    CompletedSteps int
    Suggestion   string // "已完成数据收集，报告生成失败，可重试此步"
}
```

这在产品体验上是巨大差别：
「任务失败」vs「已完成 20/25 步，卡在报告生成，点击重试继续」。

## 8. 练习（必做）

1. 实现 `RuntimeError` 分类 + 一个 `classify(err) *RuntimeError` 函数，覆盖 6 类
2. 实现带 jitter 的退避重试，写测试验证退避序列在预期区间内
3. 实现 `ToolExecLog` 幂等层，写测试：同一 `ToolCallID` 调用两次，工具只真实执行一次
4. 实现 `StuckDetector`，用 mock LLM（永远返回同一 tool call）验证生效
5. 实现工具级熔断器（Closed/Open/HalfOpen），写测试覆盖三态转换
6. **综合推演**：写一份「转账 Agent」的失败模式分析（FMEA 表），列出 10 种失败场景
   及对应策略。这份文档可以直接放进面试作品集

## 9. 本节自检

- [ ] 能列出 6 类失败并说明各自可重试性
- [ ] 能解释「模型输出错误要喂回模型」的设计哲学
- [ ] 能说清 `Retryable` 与 `FeedToModel` 是两个独立维度
- [ ] 能解释为什么必须先写 pending 再执行工具
- [ ] 能说明 pending 状态下三种工具性质的不同恢复策略
- [ ] 能讲清停滞检测的三种病态与分级处理
- [ ] 能把 Gateway fallback 链的经验映射到 LLM 降级
