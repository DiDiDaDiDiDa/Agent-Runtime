# 里程碑与验收

## M1：能跑通（V1）

验收：

```bash
# 创建 agent
curl -X POST localhost:8080/v1/agents -d '{"name":"demo","tools":["echo"]}'

# 启动 run
curl -X POST localhost:8080/v1/agents/{id}/runs -d '{"goal":"say hello"}'

# 查询状态
curl localhost:8080/v1/runs/{run_id}
```

状态最终为 `completed`，并能看到 tool 调用记录。

## M2：可靠执行（V2）

验收：

- tool 超时会失败并按策略重试
- 进程重启后未完成 run 可 resume
- 支持 streaming token / event 回调（二选一先做）

## M3：企业能力雏形（V3）

验收：

- 至少一个 human approval 节点
- 至少两个 agent 协作（manager + worker）
- OpenTelemetry trace 可见 LLM/Tool span

## 作品集包装名

**Zhenyu Agent Runtime Engine**

简历一句话：

> 用 Go 实现可恢复的 Agent Runtime，覆盖生命周期管理、Tool Runtime、Workflow 执行与可观测，可作为 LLM Gateway 之上的 Agent 执行层。
