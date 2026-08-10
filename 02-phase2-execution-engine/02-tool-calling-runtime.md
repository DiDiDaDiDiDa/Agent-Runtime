# Tool Calling Runtime

## 1. 标准链路

```text
LLM
 |
Function Call
 |
Tool Registry
 |
Executor
 |
Result
 |
LLM
```

## 2. 工具抽象（插件系统）

你做过 Gateway Plugin，这里几乎同构：

```go
type Tool interface {
    Name() string
    Description() string
    Schema() any // JSON Schema
    Execute(ctx context.Context, input any) (any, error)
}
```

Registry：

```go
type Registry struct {
    tools map[string]Tool
}

func (r *Registry) Register(t Tool) { r.tools[t.Name()] = t }
func (r *Registry) Get(name string) (Tool, bool) { ... }
```

## 3. Runtime 必须补齐的横切能力

| 能力 | 为什么必须 |
|------|------------|
| 鉴权 | 工具可能有副作用 |
| 超时 | 防止挂死 |
| 限流 | 外部 API 配额 |
| 审计日志 | 合规与排障 |
| 结果大小限制 | 防 context 爆炸 |
| 错误分类 | 可重试 vs 不可重试 |

## 4. 与 MCP 的关系

MCP（Model Context Protocol）提供标准化工具/资源接入。

Runtime 视角：

- MCP Client = Tool Provider 适配层
- Runtime 仍要管：权限、超时、编排、状态

不要把「接了 MCP」等同于「有了 Runtime」。

## 5. 练习

1. 实现 `echo` / `http_get` 两个 tool
2. LLM 输出 function call JSON，由 executor 分发
3. 给 tool 增加 2s timeout
