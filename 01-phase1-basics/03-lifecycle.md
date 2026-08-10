# Agent 生命周期

## 1. 生命周期阶段

```text
Created
   ↓
Planning
   ↓
Executing
   ↓
WaitingTool
   ↓
Completed
   ↓
Failed（任意阶段可转入）
```

可扩展阶段（企业场景）：

- `WaitingApproval`（人工审批）
- `Paused`
- `Cancelled`
- `Compensating`（补偿/回滚）

## 2. 与 K8s Pod 生命周期对照

| Pod | Agent |
|-----|-------|
| Pending | Created / Planning |
| Running | Executing / WaitingTool |
| Succeeded | Completed |
| Failed | Failed |
| Unknown | 心跳丢失 / 状态不一致 |

这个类比在面试中非常好用：你不是在「调模型」，你是在「管运行时」。

## 3. 生命周期管理器职责

```text
Agent Manager
├── Create(agentSpec)
├── Start(runID)
├── Pause / Resume
├── Cancel
├── GetState
└── GC / TTL cleanup
```

## 4. 异常路径（比 happy path 更重要）

- LLM timeout
- Tool 5xx
- Context 超限
- 用户取消
- 进程崩溃后恢复
- 重复回调（idempotency）

## 5. Checklist

- [ ] 能画出含 Failed / Cancelled 的状态图
- [ ] 能说明崩溃后如何从 checkpoint 恢复
- [ ] 能说明取消操作的幂等性
