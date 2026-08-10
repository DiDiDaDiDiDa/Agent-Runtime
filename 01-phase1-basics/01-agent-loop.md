# Agent Loop

## 1. 最基础循环

```text
while true:
    receive goal
    think
    call tool
    observe result
    update state
    if done: break
```

## 2. 天气报告示例

用户目标：

> 查询上海天气并写报告

Runtime 路径：

```text
Goal
  ↓
Planner
  ↓
Tool Call(weather)
  ↓
Observation
  ↓
LLM reasoning
  ↓
Generate report
  ↓
Completed
```

## 3. 伪代码（Go 风格）

```go
func RunAgent(ctx context.Context, goal string, tools ToolRegistry, llm LLM) (*AgentState, error) {
    state := NewState(goal)

    for !state.Done() {
        thought, err := llm.Think(ctx, state)
        if err != nil {
            return state, err
        }

        if thought.FinalAnswer != "" {
            state.Complete(thought.FinalAnswer)
            break
        }

        result, err := tools.Execute(ctx, thought.ToolCall)
        if err != nil {
            state.RecordError(err)
            // retry / fallback policy here
            continue
        }

        state.AppendObservation(result)
    }

    return state, nil
}
```

## 4. Runtime 在 Loop 中真正要管的事

| 步骤 | Runtime 职责 |
|------|--------------|
| receive goal | 校验、鉴权、创建 run |
| think | 组装 context、调用 LLM、记录 token |
| call tool | 权限、超时、并发、沙箱 |
| observe | 规范化结果、写回 state |
| update state | 持久化、checkpoint |
| exit | 输出、回调、审计 |

## 5. 练习

1. 不用框架，手写一个 50 行以内的 loop
2. 人为制造 tool 失败，观察 loop 是否能继续
3. 给 loop 加上最大步数，防止死循环
