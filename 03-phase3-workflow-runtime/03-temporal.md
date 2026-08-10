# Temporal（强烈建议）

## 1. 为什么企业级 Agent 需要它（或同类思想）

Agent 最大问题之一：

> LLM / Tool **可能失败**，任务不能丢。

Durable Execution 保证：

- 进程挂了可恢复
- 重试策略一等公民
- 长时间等待（审批、外部事件）不占死资源

## 2. 核心概念

| 概念 | 含义 |
|------|------|
| Workflow | 编排逻辑（确定性） |
| Activity | 有副作用的实际工作（LLM/Tool） |
| Retry | 失败重试策略 |
| Timer | 延迟/超时 |
| Signal/Query | 外部交互与状态查询 |

## 3. 与 Agent Runtime 的贴合点

```text
Agent Task  ≈ Workflow
Tool Call   ≈ Activity
LLM Call    ≈ Activity
Approval    ≈ Signal + wait
State query ≈ Query
```

## 4. 学习路径

1. 官方「hello workflow」
2. Activity 重试与超时
3. 模拟 human approval（signal）
4. 把一个多步骤 Agent 改造成 Workflow

## 5. 面试可讲的一句话

> 我把 Agent 执行建模为 Durable Workflow：规划与状态转移在 Workflow，  
> 模型调用和工具调用作为 Activity；这样崩溃、超时、人工审批都能恢复，而不是靠本地 for-loop 碰运气。
