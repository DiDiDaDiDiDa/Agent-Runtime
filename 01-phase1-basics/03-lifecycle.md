# Agent 生命周期管理

## 1. 两级生命周期（先分清层次）

大多数人只讲一级，混在一起说不清。实际是**两级嵌套**：

```text
Run 生命周期（一次任务，可能几分钟到几小时）
 └── Step 生命周期（一轮 think→act→observe，秒级）
      ├── LLM 调用
      └── Tool 调用
```

| 层级 | 生命周期长度 | 关注点 | 类比 |
|------|------------|--------|------|
| Run | 分钟~小时 | 状态持久化、恢复、取消、TTL 回收 | K8s Pod |
| Step | 秒~分钟 | 超时、重试、并发、幂等 | 单次 HTTP 请求 |

**为什么必须分开**：超时策略不同。Run 级超时 30 分钟，Step 级超时 60 秒。
一个 Step 卡住不该拖死整个 Run，而是该失败重试或换策略。

这个区分在面试里直接体现深度——你在讲**分层的超时与重试模型**，不是「加个 timeout」。

## 2. Run 状态机（完整版）

```text
              ┌──────────┐
              │ Created  │
              └────┬─────┘
                   ↓
              ┌──────────┐      ┌────────┐
        ┌────►│ Planning │◄─────│ Paused │
        │     └────┬─────┘      └───▲────┘
        │          ↓                │
        │     ┌───────────┐         │ pause
        └─────│ Executing │─────────┘
     re-plan  └──┬─────┬──┘
                 │     ↓
                 │  ┌──────────────┐
                 │  │ WaitingTool  │
                 │  └──────┬───────┘
                 │         │ (回到 Executing)
                 ↓
          ┌─────────────┐
          │  Completed  │  终态
          └─────────────┘

  任意非终态 ──► Failed（终态）
  任意非终态 ──► Cancelled（终态）
```

企业场景常见扩展态：

| 状态 | 触发场景 | 特殊要求 |
|------|---------|---------|
| `WaitingApproval` | 高危操作需人工审批 | 需超时兜底（审批人不在？） |
| `WaitingInput` | 缺参数问用户 | 需会话唤回机制 |
| `Compensating` | 已产生副作用需回滚 | 需补偿事务（Saga） |
| `Suspended` | 资源不足主动挂起 | 需重新排队 |

## 3. 与 K8s Pod 生命周期对照（你的迁移优势）

| Pod | Agent Run | 相同的工程问题 |
|-----|-----------|--------------|
| Pending | Created / Planning | 准入校验、配额检查、排队 |
| Running | Executing / WaitingTool | 健康检查、资源限额 |
| Succeeded | Completed | 结果保留策略 |
| Failed | Failed | 失败原因分类、是否重启 |
| Unknown | 心跳丢失 | 节点失联 vs 真的挂了 |
| Terminating | Cancelled（优雅退出中） | grace period、清理副作用 |

深挖三个可直接搬运的机制：

### 3.1 restartPolicy → 重试策略

K8s：`Always / OnFailure / Never`
Agent：区分**可重试失败**（LLM 429、Tool 503）与**不可重试失败**（参数非法、鉴权失败）。

### 3.2 terminationGracePeriodSeconds → 优雅取消

收到取消不能立刻 kill：正在执行的 Tool 可能已经产生副作用（转账、发邮件）。
正确做法：**标记取消 → 等当前 Step 结束 → 不再进入下一步 → 落盘 → 返回**。
超过 grace period 才强制中断。

### 3.3 TTL Controller → Run 回收

completed/failed 的 run 不能永久留在热存储。

```text
Redis 热态：TTL 1h（完成后）
PG 记录：保留 30 天（可查）
S3 归档：保留 1 年（审计合规）
```

## 4. Lifecycle Manager 的接口设计

```go
type LifecycleManager interface {
    // 创建：校验 + 配额 + 落盘，不启动
    Create(ctx context.Context, spec RunSpec) (*AgentState, error)
    // 启动：可能异步（丢进队列由 worker 执行）
    Start(ctx context.Context, runID string) error
    // 暂停：等当前 step 结束后停在 Paused
    Pause(ctx context.Context, runID string) error
    // 恢复：从 checkpoint 继续
    Resume(ctx context.Context, runID string) error
    // 取消：幂等，可重复调用
    Cancel(ctx context.Context, runID string, reason string) error
    // 查询
    Get(ctx context.Context, runID string) (*AgentState, error)
    // 崩溃恢复：扫描孤儿 run
    RecoverOrphans(ctx context.Context) (int, error)
}
```

### Create 与 Start 为什么分开

同 K8s 的 `create` 与 `schedule` 分离：

- Create 是**同步**的准入控制（配额、参数、权限），失败立刻告诉用户
- Start 是**异步**的执行调度（可能排队等 worker）

合在一起会导致：要么用户等到 run 跑完才拿到响应，要么配额超限也返回成功。

## 5. 取消的正确实现（面试高频）

### 难点：取消是分布式的

发起取消的是 API 服务，执行 loop 的是 worker 进程。两者不在同一进程。

```text
用户 → API Server ──① 写 DB: cancel_requested=true
                   └─② 发 Redis pub/sub 通知
                                    ↓
                        Worker 进程 ──③ 收到通知 → cancel(ctx)
                                    └─④ loop 下轮检查 ctx.Err() → 退出
```

### 为什么要 DB + pub/sub 双写

| 机制 | 作用 | 失效场景 |
|------|------|---------|
| DB 标记 | 兜底，worker 每步轮询也能发现 | 有延迟（最多一步） |
| pub/sub | 实时性，秒级生效 | 消息可能丢、worker 可能刚重启 |

单用 pub/sub 会漏（消息丢了就永远取消不掉），单用 DB 轮询会慢。双写互补。

### 幂等要求

`Cancel(runID)` 被调 10 次，结果必须与调 1 次相同：

```go
func (m *manager) Cancel(ctx context.Context, runID, reason string) error {
    st, err := m.store.Get(ctx, runID)
    if err != nil {
        return err
    }
    // 已是终态 → 直接返回成功，不报错
    if st.Exec.Status.IsTerminal() {
        return nil
    }
    if err := st.Exec.TransitionTo(StatusCancelled); err != nil {
        return err
    }
    st.Meta.CancelReason = reason
    if err := m.store.Save(ctx, st); err != nil {
        if errors.Is(err, ErrVersionConflict) {
            return m.Cancel(ctx, runID, reason) // 重读重试
        }
        return err
    }
    return m.bus.Publish(ctx, "run.cancel", runID)
}
```

**关键**：已终态返回 `nil` 而不是错误。取消一个已完成的任务，用户的意图（「让它别跑了」）
已经满足，报错反而让调用方困惑。

## 6. 崩溃恢复：孤儿 Run 检测

进程被 OOM kill，状态停在 `executing`，但没有任何 worker 在跑它。这叫**孤儿 run**。

### 检测机制：心跳 + 租约

```go
// worker 每 10s 更新一次
UPDATE agent_runs SET heartbeat_at = now(), worker_id = $1 WHERE run_id = $2

// 恢复扫描（定时任务，每分钟跑）
SELECT run_id FROM agent_runs
WHERE status IN ('planning','executing','waiting_tool')
  AND heartbeat_at < now() - interval '60 seconds'
```

心跳超时 = 该 run 失去主人 → 重新调度或标记失败。

### 恢复决策：不是所有 run 都该自动恢复

| 情况 | 处理 | 理由 |
|------|------|------|
| 停在 planning | 直接重试该步 | LLM 调用无副作用，重试安全 |
| 停在 waiting_tool | **查工具是否已执行** | 可能已转账，重跑会重复扣款 |
| 恢复次数 > 3 | 标记 failed | 反复崩溃说明有确定性 bug |

第二条是重点：**要恢复必须先解决 Tool 幂等**（下一节 `04-error-and-recovery.md`）。
不做幂等就自动恢复，等于把一次性副作用变成多次。

## 7. 练习（必做）

1. 画出含 `WaitingApproval` 与 `Compensating` 的完整状态图
2. 实现 `Cancel` 幂等版本，写测试：并发调用 10 次，验证只有一次真正迁移
3. 写孤儿扫描 SQL + 恢复决策逻辑，覆盖上表三种情况
4. 设计优雅取消：`Cancel` 后如何等当前 Tool 完成？grace period 超时怎么办？
5. 推演场景：worker A 心跳超时被判孤儿，run 被 worker B 接管，此时 A 复活了。
   如何防止两个 worker 同时跑同一个 run？（提示：用 `version` 或 `worker_id` 做 fencing）

## 8. 本节自检

- [ ] 能说清 Run 级与 Step 级生命周期的区别与各自超时策略
- [ ] 能默画含 Paused / Cancelled / Failed 的完整状态图
- [ ] 能解释 Create 与 Start 为什么分离
- [ ] 能说明取消为什么要 DB + pub/sub 双机制
- [ ] 能说清孤儿检测原理，以及为什么 `waiting_tool` 不能盲目重试
- [ ] 能回答第 5 题的 fencing 问题
