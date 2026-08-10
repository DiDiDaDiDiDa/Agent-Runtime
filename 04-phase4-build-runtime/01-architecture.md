# Mini Agent Runtime 架构

## 1. 模块划分

```text
cmd/server            # HTTP/gRPC 入口
internal/api          # 请求 DTO
internal/manager      # Agent 生命周期
internal/planner      # 规划（可先 mock / 调 LLM）
internal/executor     # 步骤执行
internal/tool         # Tool 接口与内置工具
internal/memory       # 短记忆 / 摘要
internal/store        # 状态存储（文件/Redis/PG）
internal/obs          # metrics / tracing
pkg/types             # 公共类型
```

## 2. 核心 API（建议）

```text
POST   /v1/agents
POST   /v1/agents/{id}/runs
GET    /v1/runs/{run_id}
POST   /v1/runs/{run_id}/cancel
POST   /v1/runs/{run_id}/approve
GET    /v1/runs/{run_id}/events
```

## 3. 关键类型

```go
type AgentSpec struct {
    Name         string
    SystemPrompt string
    Tools        []string
    MaxSteps     int
}

type Run struct {
    ID        string
    AgentID   string
    Goal      string
    Status    string
    State     AgentState
    CreatedAt time.Time
    UpdatedAt time.Time
}
```

## 4. 非功能需求（从 V1 就要想）

| 项 | 最低要求 |
|----|----------|
| 可恢复 | run 中断后可从 checkpoint 继续 |
| 可观测 | run_id 贯穿日志 |
| 安全 | tool allowlist |
| 性能 | 单机先够用，接口不要堵死 |
