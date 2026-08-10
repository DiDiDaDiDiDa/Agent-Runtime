# Observability（你的优势项）

## 1. Agent Trace 模型

```text
Agent Trace
  Task
   |
  Step1
   |
  Tool Call
   |
  LLM Call
   |
  Result
```

对齐 OpenTelemetry：

- Trace = 一次 Agent Run
- Span = Step / LLM / Tool
- Attributes = model, tokens, tool_name, retry_count, status

## 2. 三大支柱

| 支柱 | 看什么 |
|------|--------|
| Logs | 事件细节、错误栈 |
| Metrics | 成功率、时延、token、成本 |
| Traces | 因果链与瓶颈 |

## 3. 建议指标

- `agent_run_success_rate`
- `agent_step_latency_ms`
- `llm_tokens_total`
- `tool_error_rate`
- `retry_count`
- `human_approval_wait_seconds`
- `cost_per_successful_run`

## 4. 面试加分点

把 Gateway 已有可观测经验迁移过来：

> 我在 LLM Gateway 已做请求级 metrics/trace；  
> 在 Agent Runtime 把粒度下沉到 Step/Tool/LLM，形成可回放执行轨迹。

## 5. 练习

为 Mini Runtime 定义 8 个 span attribute 命名规范，并写一个示例 JSON trace。
