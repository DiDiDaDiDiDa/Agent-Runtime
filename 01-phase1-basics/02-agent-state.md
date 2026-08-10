# Agent State

## 1. 核心认知

Agent **不是一次 HTTP 请求**。

它是跨多轮 LLM / Tool 调用的**有状态过程**，必须可保存、可恢复、可审计。

## 2. 最小状态模型

```go
type Message struct {
    Role    string // system / user / assistant / tool
    Content string
}

type Result struct {
    ToolName string
    Input    any
    Output   any
    Error    string
}

type AgentState struct {
    Task        string
    Messages    []Message
    CurrentStep int
    ToolResults []Result
    Status      string // created / planning / executing / waiting_tool / completed / failed
}
```

## 3. 状态机思维

```text
Created
  → Planning
  → Executing
  → WaitingTool
  → Executing
  → Completed
  ↘ Failed
```

要点：

- 状态迁移要显式
- 非法迁移要拒绝
- 每个迁移可记录事件（event sourcing 友好）

## 4. 持久化选型（先懂取舍）

| 存储 | 适合 | 注意 |
|------|------|------|
| 内存 map | Demo | 进程挂了就丢 |
| Redis | 会话热状态 | 要有过期与备份策略 |
| PostgreSQL | 任务真相源 | schema 与迁移 |
| 对象存储 | 大日志/轨迹 | 查询不便 |

企业实践常见：

- **热状态**：Redis
- **真相源**：PostgreSQL
- **轨迹**：Trace backend / OLAP

## 5. 练习

1. 为 `Status` 写合法迁移表
2. 给 state 加 `Version` 字段，模拟乐观锁
3. 设计 `Checkpoint()`：哪些字段必须落盘
