# Agent State：状态模型

## 1. 为什么状态是 Runtime 的地基

一句话：**能不能恢复，决定它是 Runtime 还是 Demo。**

对比你熟悉的场景：

| 场景 | 无状态可以吗 | 原因 |
|------|------------|------|
| HTTP API | 可以 | 单次请求，失败重试即可 |
| K8s Controller | 不行 | 需要 Status 记录已达成的实际状态 |
| Agent Run | 不行 | 一次 run 跨数十次 LLM/Tool 调用、可能跑几分钟到几小时 |

一个 Agent run 花了 40 步、$2 的 token，第 41 步进程被 OOM kill。
无状态设计 = 从头再来，钱和时间全丢。这是**架构缺陷**，不是运维问题。

## 2. 三层状态模型

不要把所有东西塞进一个大结构体。按**变更频率**和**持久化需求**分三层：

```text
┌─────────────────────────────────────────┐
│ L1 Conversation  对话层                  │
│   messages[]、tool_results[]             │
│   特征：只增不改（append-only）、体积大    │
├─────────────────────────────────────────┤
│ L2 Execution     执行层                  │
│   step、status、current_plan、retry_count │
│   特征：高频变更、体积小、必须强一致        │
├─────────────────────────────────────────┤
│ L3 Metadata      元数据层                │
│   run_id、user_id、tokens、cost、trace_id │
│   特征：审计与计费用，写多读少             │
└─────────────────────────────────────────┘
```

**为什么分层**：L2 每步都变但很小（适合 Redis 热存 + PG 落盘），
L1 体积大但只追加（适合对象存储或专门的 message 表），
L3 是计费与审计真相源（必须强一致、不可篡改）。

混在一起的后果：每步 checkpoint 都要序列化整个对话历史，第 40 步时单次写入几十 KB。

## 3. 完整结构体设计（Go）

```go
type RunStatus string

const (
    StatusCreated    RunStatus = "created"
    StatusPlanning   RunStatus = "planning"
    StatusExecuting  RunStatus = "executing"
    StatusWaitingTool RunStatus = "waiting_tool"
    StatusPaused     RunStatus = "paused"
    StatusCompleted  RunStatus = "completed"  // 终态
    StatusFailed     RunStatus = "failed"     // 终态
    StatusCancelled  RunStatus = "cancelled"  // 终态
)

// L1 对话层
type Message struct {
    Role       string       `json:"role"` // system/user/assistant/tool
    Content    string       `json:"content"`
    ToolCalls  []ToolCall   `json:"tool_calls,omitempty"`
    ToolCallID string       `json:"tool_call_id,omitempty"` // 关联请求，必须有
    Tokens     int          `json:"tokens"`
    CreatedAt  time.Time    `json:"created_at"`
}

type ToolCall struct {
    ID        string          `json:"id"`   // 幂等键，由 LLM 生成
    Name      string          `json:"name"`
    Arguments json.RawMessage `json:"arguments"`
}

type Observation struct {
    ToolCallID string        `json:"tool_call_id"`
    Output     string        `json:"output"`
    Error      string        `json:"error,omitempty"`
    Duration   time.Duration `json:"duration"`
    Truncated  bool          `json:"truncated"` // 结果过大被裁剪
}

// L2 执行层
type ExecState struct {
    Status      RunStatus `json:"status"`
    Step        int       `json:"step"`
    RetryCount  int       `json:"retry_count"`
    LastError   string    `json:"last_error,omitempty"`
    Version     int64     `json:"version"` // 乐观锁
}

// L3 元数据层
type RunMeta struct {
    RunID      string    `json:"run_id"`
    UserID     string    `json:"user_id"`
    TenantID   string    `json:"tenant_id"`
    TraceID    string    `json:"trace_id"` // 串联 o11y
    TokensIn   int       `json:"tokens_in"`
    TokensOut  int       `json:"tokens_out"`
    CostCents  int64     `json:"cost_cents"` // 整数存钱，别用 float
    CreatedAt  time.Time `json:"created_at"`
    UpdatedAt  time.Time `json:"updated_at"`
}

type AgentState struct {
    Meta         RunMeta       `json:"meta"`
    Exec         ExecState     `json:"exec"`
    Goal         string        `json:"goal"`
    Messages     []Message     `json:"messages"`
    Observations []Observation `json:"observations"`
}
```

### 几个容易踩的细节

| 字段 | 为什么这样设计 |
|------|--------------|
| `ToolCall.ID` | LLM 生成的唯一 ID，是**工具去重与幂等的天然键**，别自己造 |
| `Observation.Truncated` | 工具返回 10MB 时必须截断，但要让模型知道「被截了」 |
| `Version` | 乐观锁，防止并发写状态互相覆盖 |
| `CostCents int64` | 金额用整数，float 累加会有精度问题 |
| `TraceID` | 从入口透传，Phase 5 可观测性全靠它 |

## 4. 状态迁移的合法性矩阵

**显式定义合法迁移，拒绝非法迁移**——这是状态机的核心纪律。

| From \ To | planning | executing | waiting_tool | paused | completed | failed | cancelled |
|-----------|:--------:|:---------:|:------------:|:------:|:---------:|:------:|:---------:|
| created | ✅ | — | — | — | — | ✅ | ✅ |
| planning | — | ✅ | — | ✅ | — | ✅ | ✅ |
| executing | ✅ | — | ✅ | ✅ | ✅ | ✅ | ✅ |
| waiting_tool | — | ✅ | — | — | — | ✅ | ✅ |
| paused | ✅ | ✅ | — | — | — | ✅ | ✅ |
| completed | — | — | — | — | — | — | — |
| failed | — | — | — | — | — | — | — |
| cancelled | — | — | — | — | — | — | — |

三条铁律：

1. **终态不可迁出**（completed/failed/cancelled 是吸收态）
2. **任意非终态都能进 failed/cancelled**（异常与取消随时可能来）
3. **非法迁移返回错误，不要静默忽略**

```go
var allowed = map[RunStatus][]RunStatus{
    StatusCreated:     {StatusPlanning, StatusFailed, StatusCancelled},
    StatusPlanning:    {StatusExecuting, StatusPaused, StatusFailed, StatusCancelled},
    StatusExecuting:   {StatusPlanning, StatusWaitingTool, StatusPaused,
                        StatusCompleted, StatusFailed, StatusCancelled},
    StatusWaitingTool: {StatusExecuting, StatusFailed, StatusCancelled},
    StatusPaused:      {StatusPlanning, StatusExecuting, StatusFailed, StatusCancelled},
    // 终态不出现在 key 中 → 任何迁移都非法
}

func (s *ExecState) TransitionTo(next RunStatus) error {
    for _, ok := range allowed[s.Status] {
        if ok == next {
            s.Status = next
            s.Version++
            return nil
        }
    }
    return fmt.Errorf("illegal transition %s → %s", s.Status, next)
}
```

**面试加分**：主动说「我用 map 定义白名单而不是 switch 散落在各处，
这样迁移规则是**数据**而不是**代码**，可以被测试穷举遍历」。

## 5. 持久化：Snapshot vs Event Sourcing

两条路线，各有取舍。**面试高频对比题**。

### Snapshot（快照）

每次 checkpoint 存完整状态。

```text
step 1 → {full state v1}
step 2 → {full state v2}   ← 覆盖或新版本
```

| 优点 | 缺点 |
|------|------|
| 恢复快（读一条） | 写放大（每步写全量） |
| 实现简单 | 丢失中间过程细节 |
| 查询直观 | 大对话时单次写入很大 |

### Event Sourcing（事件溯源）

只追加事件，状态由重放得出。

```text
RunCreated{goal}
StepStarted{step:1}
ToolCalled{id, name, args}
ToolReturned{id, output}
StepCompleted{step:1}
RunCompleted{answer}
```

| 优点 | 缺点 |
|------|------|
| 完整审计轨迹（合规友好） | 恢复需重放（可用定期快照优化） |
| 天然支持时间旅行 / 调试 | 实现复杂，事件 schema 要版本化 |
| 写入小且顺序（append-only 友好） | 查询当前态需投影（projection） |

### 实际怎么选

**混合方案**（生产常见，也是推荐答案）：

```text
事件流（真相源，append-only）
   +
定期快照（每 N 步，加速恢复）
   +
热状态缓存（Redis，服务当前查询）
```

恢复逻辑：`读最近快照 → 重放快照之后的事件 → 得到当前态`。

这和 **Temporal 的 event history + replay** 是同一思路。Phase 3 会深入。

**Phase 1 只做 Snapshot**，但要能讲清为什么生产要上混合方案。

## 6. 并发安全：乐观锁

场景：用户点了「取消」，同时 loop 正在写 checkpoint。两个写入竞争。

```go
func (s *PGStore) Save(ctx context.Context, st *AgentState) error {
    res, err := s.db.ExecContext(ctx, `
        UPDATE agent_runs
        SET status = $1, step = $2, payload = $3, version = version + 1
        WHERE run_id = $4 AND version = $5`,
        st.Exec.Status, st.Exec.Step, payload, st.Meta.RunID, st.Exec.Version)
    if err != nil {
        return err
    }
    n, _ := res.RowsAffected()
    if n == 0 {
        return ErrVersionConflict // 有人先改了，需重读后重试
    }
    st.Exec.Version++
    return nil
}
```

冲突处理策略：

| 冲突方 | 谁赢 | 理由 |
|--------|------|------|
| loop checkpoint vs 用户取消 | **取消赢** | 用户意图优先，loop 下轮检查 ctx 自然退出 |
| 两个 loop 实例（重复调度） | **先到赢** | 后到者版本冲突 → 判定自己是重复实例，退出 |

第二条很重要：它顺手解决了**重复调度导致同一 run 跑两遍**的问题。

## 7. 存储选型对照

| 存储 | 层 | 用途 | 注意 |
|------|-----|------|------|
| 内存 map | 全部 | 单机 Demo / 单测 | 进程挂即丢，不能上生产 |
| Redis | L2 | 热状态、分布式锁 | 要设 TTL；不能当真相源 |
| PostgreSQL | L2+L3 | 真相源、审计 | JSONB 存 payload 很顺手 |
| S3 / OSS | L1 | 大对话历史、轨迹归档 | 便宜，但查询不便 |
| ClickHouse | L3 | 成本分析、指标聚合 | 写多读少的分析场景 |

推荐起步组合：**PostgreSQL（真相源）+ Redis（热态）**。别一上来搞五种存储。

## 8. 练习（必做）

1. 实现 `TransitionTo` 并写**穷举测试**：遍历所有 (from, to) 组合，验证与矩阵一致
2. 给 `AgentState` 加 `Fork()` 方法，思考 Tree Search 拓扑需要深拷贝哪些字段
3. 设计 `agent_runs` 表 DDL：哪些字段建索引？（提示：`(tenant_id, status)`、`updated_at`）
4. 模拟版本冲突：两个 goroutine 并发 Save，验证一个成功一个拿到 `ErrVersionConflict`
5. 把 Snapshot 改造成 Event Sourcing：定义 6 种事件 + `Replay(events) *AgentState`

## 9. 本节自检

- [ ] 能说清三层状态模型的划分依据（变更频率 + 持久化需求）
- [ ] 能默画状态迁移矩阵，说出三条铁律
- [ ] 能对比 Snapshot 与 Event Sourcing 的取舍，并给出混合方案
- [ ] 能解释乐观锁如何顺带解决重复调度
- [ ] 能说明 `ToolCall.ID` 为什么是幂等的天然键
