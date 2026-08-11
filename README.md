# Agent Runtime

> 面向 **AI Gateway / LLM Infra / 香港 AI Infrastructure Engineer** 求职的 Agent Runtime 学习仓库。  
> 目标不是「用 LangChain 写几个 Agent Demo」，而是把能力沉淀为 **AI Agent 执行引擎（Execution Engine）/ Agent Infrastructure**。

## 为什么学这个

结合现有能力栈：

| 能力            | 状态  | 与 Agent Runtime 的映射         |
| ------------- | --- | --------------------------- |
| Go 后端 10 年    | ✅   | Runtime / Executor 实现语言     |
| Gateway 架构    | ✅   | Agent Request 入口、路由、限流      |
| DevOps / K8s  | ✅   | 生命周期、调度、可观测                 |
| LLM API 管理    | ✅   | Planner ↔ Model Provider 链路 |
| Middleware 思维 | ✅   | Tool Plugin、拦截器、重试链         |

这些能力天然适合做 **Agent Runtime**，而不是纯应用层 Prompt 拼装。

## Agent Runtime 在系统中的位置

```text
                 User
                  |
                  v
          Agent Runtime
                  |
     +------------+-------------+
     |            |             |
 Planner      Memory       Tool Runtime
     |            |             |
     v            v             v
  LLM        Vector DB      MCP/API
                  |
                  v
              Execution
                  |
                  v
             Result
```

**一句话定义：**

> Agent Runtime 管理 Agent 的生命周期、状态、任务执行、工具调用和异常恢复。  
> 类比：Kubernetes 管 Pod，JVM 管 Java 程序，Workflow Engine 管流程——**Agent Runtime 管 Agent**。

## 6 个月目标能力

能设计并部分实现：

**Enterprise Agent Runtime**

- Agent 生命周期管理
- Planning
- Tool Calling
- Memory
- Context Management
- Multi Agent
- Workflow Execution
- Human Approval
- Retry / Fallback
- Observability

对应岗位方向：

- AI Infrastructure Engineer
- Agent Platform Engineer
- LLM Platform Engineer

## 学习路线（约 100 小时）

| 阶段 | 时间 | 目标 | 目录 |
|------|------|------|------|
| Phase 1 | 14h | 理解 Agent Runtime 基础 | [01-phase1-basics](./01-phase1-basics/) ✍️ 内容已展开 |
| Phase 2 | 20h | 掌握 Agent 执行模型 | [02-phase2-execution-engine](./02-phase2-execution-engine/) |
| Phase 3 | 20h | 学习 Workflow Runtime | [03-phase3-workflow-runtime](./03-phase3-workflow-runtime/) |
| Phase 4 | 20h | 自己实现 Runtime | [04-phase4-build-runtime](./04-phase4-build-runtime/) |
| Phase 5 | 20h | 企业级设计 | [05-phase5-enterprise](./05-phase5-enterprise/) |
| 月度节奏 | — | 6 个月落地节奏 | [06-monthly-plan](./06-monthly-plan/) |

## 仓库结构

```text
Agent Runtime/
├── README.md
├── 00-overview/                 # 总览、定位、职业路径
├── 01-phase1-basics/            # ✍️ 已展开：Loop / State / Lifecycle / 异常恢复 / Lab / 自测
├── 02-phase2-execution-engine/  # Task / Tool / Context
├── 03-phase3-workflow-runtime/  # DAG / LangGraph / Temporal
├── 04-phase4-build-runtime/     # Mini Agent Runtime（Go）
├── 05-phase5-enterprise/        # Multi-Agent / Memory / O11y
├── 06-monthly-plan/             # 6 个月执行表
├── resources/                   # 论文、框架、参考链接
├── projects/                    # 实战项目规格与里程碑
└── notes/                       # 学习笔记模板
```

## 与当前工作的结合：Aidy Gateway → AI Runtime Gateway

```text
现在：
  LLM Gateway

未来：
  Agent Request
        |
  Agent Runtime
        |
  LLM Gateway
        |
  Model Provider
```

职业标签演进：

```text
AI Gateway Engineer
        ↓
AI Infrastructure & Agent Runtime Engineer
```

长期路径：

```text
Backend Engineer
  → AI Platform Engineer
  → Agent Infrastructure Architect
```

这个方向在香港、新加坡、欧美都更稀缺，也更能复用 10 年工程积累。

## 快速开始

1. 读 [00-overview](./00-overview/01-定位与目标.md)
2. 按 Phase 1 → 5 顺序推进，每阶段有 checklist
3. 同步在 `projects/` 落地 **Zhenyu Agent Runtime Engine**
4. 笔记写在 `notes/`，每月复盘一次

## 最终作品目标

**Zhenyu Agent Runtime Engine**

- Go Runtime
- MCP
- Workflow
- Memory
- Observability

用于香港 AI Infrastructure 岗位作品集与面试叙事主线。

## 许可证

学习笔记与方案文档，仅供个人学习与求职准备使用。
