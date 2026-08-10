# 项目规格：Zhenyu Agent Runtime Engine

## 一句话

Go 实现的企业向 Mini Agent Runtime，可作为 LLM Gateway 之上的 Agent 执行层。

## 目标用户

- 需要把 LLM 调用升级为可恢复任务的平台团队
- AI Gateway / AI Infra 工程师作品集评审者

## 范围

### In Scope

- Agent / Run API
- Planner + Executor
- Tool Registry + MCP 适配
- State checkpoint
- Retry / Timeout
- Basic multi-agent
- Trace / metrics

### Out of Scope（第一版不做）

- 完整 UI 控制台
- 多租户计费完整方案
- 自动模型训练

## 成功指标

| 指标 | 目标 |
|------|------|
| 崩溃恢复成功率 | ≥ 95%（测试场景） |
| 关键路径有 trace | 100% |
| 工具超时可控 | 100% 可配置 |
| Demo 可讲时长 | ≤ 10 分钟讲清架构 |

## 与求职的连接

香港 / 新加坡 AI Infrastructure 岗位叙事：

> 不只是会用 Agent 框架，而是能做 Agent 基础设施。
