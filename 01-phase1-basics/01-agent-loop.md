# Agent Loop：执行模型

## 1. 一句话本质

> **Agent Loop = 带反馈的解释器循环（interpreter loop with feedback）。**

拆开看，和你熟悉的东西一一对应：

| Agent 组件 | 类比 | 说明 |
|-----------|------|------|
| LLM | 取指 + 译码单元 | 读当前状态，决定下一条「指令」 |
| Tool | 执行单元 / syscall | 真正产生副作用的地方 |
| State | 寄存器 + 内存 | 跨轮次携带的上下文 |
| Runtime | OS 内核 | 调度、隔离、限额、恢复 |

**关键认知**：LLM 只负责「决策下一步」，它不是 Runtime。
Runtime 是那个不断喂状态给 LLM、执行它的决定、把结果写回状态的循环体。

这个区分是你的核心竞争力——大多数候选人把两者混在一起说。

## 2. 从已有经验迁移（你的优势区）

### 2.1 K8s Reconcile Loop

```text
for {
    desired := getSpec()      // 用户目标
    actual  := getStatus()    // 当前状态
    if diff := compare(); diff != nil {
        act(diff)             // 执行动作
    }
}
```

Agent Loop 就是它的 LLM 版本：

| K8s Controller | Agent Runtime |
|----------------|---------------|
| Spec（期望状态） | Goal / Task（用户目标） |
| Status（实际状态） | AgentState（已完成的观察） |
| Reconcile 差异计算 | LLM 推理下一步 |
| Action（调 API） | Tool Call |
| Requeue / backoff | 重试与退避策略 |
| Terminal state | Completed / Failed |

**最大差异**：Controller 的决策逻辑是**确定性代码**，Agent 的决策逻辑是**概率性模型**。
所以 Agent Runtime 必须比 Controller 做更多防御：步数上限、循环检测、输出校验。

### 2.2 HTTP 中间件链

Tool 调用链本质是中间件：鉴权 → 限流 → 超时 → 执行 → 记录。
你写 Gateway 的那套 `func(next Handler) Handler` 可以**直接搬过来**做 Tool 拦截器。

## 3. ReAct：最基础的 Loop 范式

ReAct = **Rea**soning + **Act**ing，交替进行。

```text
Thought:      我需要先查上海天气
Action:       weather_query(city="上海")
Observation:  {"temp": 28, "condition": "多云"}
Thought:      拿到数据了，可以写报告
Action:       finish(answer="上海今日 28℃，多云…")
```

### 为什么 ReAct 有效

- 纯 Reasoning（CoT）会**幻觉事实**——没有外部信息校正
- 纯 Acting 不会**规划**——无法处理多步依赖
- 交替进行让每步推理都有真实观察兜底

### ReAct 的结构化表达

生产环境不用文本解析 `Thought:/Action:`，用 **function calling / tool use** 的结构化输出：

```json
{
  "thought": "需要查询天气",
  "tool_calls": [
    {"id": "call_1", "name": "weather_query", "arguments": {"city": "上海"}}
  ]
}
```

原因：文本解析脆弱（模型可能少个冒号就崩），结构化输出由 API 保证 schema。

**面试点**：能说出「早期 ReAct 靠 prompt + 正则解析，现在靠 tool use API 的
constrained decoding」，说明你懂演进而不只是读过论文。

## 4. 四种 Loop 拓扑（Runtime 要支持哪几种）

| 拓扑 | 结构 | 适合 | Runtime 成本 |
|------|------|------|-------------|
| ReAct | 单步循环，边想边做 | 探索性任务、工具多 | 低，状态线性 |
| Plan-and-Execute | 先出完整计划，再逐步执行 | 步骤可预测、要并行 | 中，需存 plan |
| Reflexion | 执行后自我批判，再重试 | 质量要求高、可迭代 | 高，多轮成本翻倍 |
| Tree Search | 分支探索 + 回溯剪枝 | 搜索空间大 | 最高，状态要可分叉 |

### 对 Runtime 的设计启示

- ReAct：状态是**线性 append**
- Plan-and-Execute：状态要存 **plan + 每步进度**，支持步骤级并行
- Reflexion：状态要存**历史尝试**，供批判时参考
- Tree Search：状态必须**可 fork / 可回滚** ← 这直接影响你的持久化设计

**先只实现 ReAct**，但结构上给后三种留扩展点（把「决定下一步」抽象成 `Planner` 接口）。

## 5. Loop 的终止条件（工程重点）

新手只写 `if done: break`，生产要管六种退出：

| 退出原因 | 判定 | 结果状态 |
|---------|------|---------|
| 正常完成 | LLM 返回 final answer | Completed |
| 步数超限 | `step >= maxSteps` | Failed(StepLimit) |
| Token 超限 | 累计 token > 预算 | Failed(TokenLimit) |
| 墙钟超时 | `ctx.Done()` | Failed(Timeout) |
| 用户取消 | cancel 信号 | Cancelled |
| 不可恢复错误 | 重试耗尽 | Failed(ToolError) |

再加一个隐蔽的：**循环停滞（poison loop）**——模型反复调同一工具同一参数。
检测方式：对 `(toolName, argsHash)` 做窗口计数，重复 N 次即中断。

## 6. 生产级 Loop 骨架（Go）

对比 demo 版，注意多出来的守卫逻辑：

```go
type LoopConfig struct {
    MaxSteps   int
    MaxTokens  int
    StepTimeout time.Duration
}

func (r *Runtime) Run(ctx context.Context, st *AgentState, cfg LoopConfig) error {
    for {
        // ① 外部取消 / 全局超时
        if err := ctx.Err(); err != nil {
            return st.Terminate(StatusCancelled, err)
        }
        // ② 资源守卫
        if st.Step >= cfg.MaxSteps {
            return st.Terminate(StatusFailed, ErrStepLimit)
        }
        if st.TokensUsed >= cfg.MaxTokens {
            return st.Terminate(StatusFailed, ErrTokenLimit)
        }

        // ③ 组装上下文（裁剪 + 压缩，见 Phase 2）
        prompt, err := r.ctxBuilder.Build(st)
        if err != nil {
            return st.Terminate(StatusFailed, err)
        }

        // ④ 决策（单步超时独立于全局）
        stepCtx, cancel := context.WithTimeout(ctx, cfg.StepTimeout)
        decision, usage, err := r.planner.Next(stepCtx, prompt)
        cancel()
        st.AddTokens(usage)

        if err != nil {
            if !retryable(err) {
                return st.Terminate(StatusFailed, err)
            }
            st.RecordRetry(err)
            continue // 由 planner 内部退避
        }

        // ⑤ 终态判定
        if decision.IsFinal() {
            st.Complete(decision.Answer)
            return r.store.Save(ctx, st) // 落盘后才算完成
        }

        // ⑥ 停滞检测
        if r.detector.IsStuck(st, decision.ToolCall) {
            return st.Terminate(StatusFailed, ErrPoisonLoop)
        }

        // ⑦ 执行工具
        obs := r.tools.Execute(stepCtx, decision.ToolCall)
        st.AppendObservation(obs) // 失败也要写回，让模型看到错误

        // ⑧ checkpoint：崩溃恢复的前提
        st.Step++
        if err := r.store.Checkpoint(ctx, st); err != nil {
            return err
        }
    }
}
```

### 逐点说明为什么这么写

| 编号 | 设计决策 | 不这么做的后果 |
|------|---------|--------------|
| ① | 每轮检查 ctx | 用户取消后 Agent 继续烧钱 |
| ② | 双重资源守卫 | 死循环 / 账单爆炸 |
| ④ | 单步超时独立 | 一次慢调用拖死整个 run |
| ⑤ | 落盘后返回 | 报告已完成但状态没存，客户端重试会重跑 |
| ⑥ | 停滞检测 | 模型鬼打墙直到 step 上限，浪费 20 次调用 |
| ⑦ | 错误也写回 state | 模型看不到失败原因，会重复同样的错 |
| ⑧ | 每步 checkpoint | 进程崩溃后只能从头重跑 |

## 7. 练习（必做）

1. **闭卷复现**：不看本文，写一个 50 行内的 loop，含步数上限
2. **注错实验**：让 tool 30% 概率返回 5xx，观察 loop 行为；再让它 100% 失败，看是否正确退出
3. **停滞复现**：写死 mock LLM 永远返回同一个 tool call，验证停滞检测生效
4. **成本推演**：假设每步 2k token、单价 $3/M，画出 maxSteps=50 时的最坏成本
5. **拓扑改造**：把 `planner.Next` 换成 Plan-and-Execute 实现，观察哪些状态字段不够用

## 8. 本节自检

- [ ] 能说清 LLM 与 Runtime 的职责边界
- [ ] 能用 K8s reconcile 类比讲 Agent Loop，并指出关键差异
- [ ] 能列出 7 种以上退出条件
- [ ] 能解释为什么 tool 错误要写回 state
- [ ] 能说明每步 checkpoint 与「只在结束时存」的取舍
