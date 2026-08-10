# Phase 4：自己实现一个 Agent Runtime（20 小时）

## 项目名

**Mini Agent Runtime**（建议 Go 实现）

## 架构

```text
                API
                 |
          Agent Manager
                 |
        +--------+-------+
        |                |
   Planner          Executor
        |                |
       LLM          Tool Runtime
                         |
                   Tool Registry
                         |
                      Memory
```

## 版本规划

### V1

- [ ] Agent 创建
- [ ] Task 执行
- [ ] Tool 调用
- [ ] State 保存

### V2

- [ ] Retry
- [ ] Timeout
- [ ] Streaming
- [ ] Callback

### V3

- [ ] Multi Agent
- [ ] Human Approval
- [ ] Observability

## 产出目录

详见同目录下的规格文档与里程碑。
