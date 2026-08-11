# Phase 1 精读清单与笔记法

## 一、三遍读法（别从头读到尾）

| 遍次 | 时间 | 目标 | 动作 |
|------|------|------|------|
| 一遍 | 10min | 知道它解决什么问题 | 只读 abstract + 图表 + conclusion |
| 二遍 | 30min | 理解方法与实验 | 读 method，跳过公式推导 |
| 三遍 | 按需 | **批判性阅读** | 找局限、想「换成我怎么做」 |

第三遍最值钱。面试官问「你觉得 ReAct 有什么问题」，只读过前两遍的答不上来。

## 二、必读清单（Phase 1）

### 1. ReAct: Synergizing Reasoning and Acting in Language Models

- arXiv 2210.03629
- **优先级**：★★★★★ 必读
- **读什么**：Thought/Action/Observation 交替的动机；为什么纯 CoT 会幻觉

带着问题读：

1. 为什么交替比「先全想完再全做」效果好？
2. 论文里的 prompt 格式（文本解析）有什么脆弱性？
3. 如果任务需要 50 步，ReAct 的上下文会怎样？

参考结论（读完自己验证）：

- 纯 Reasoning 缺外部信息校正 → 幻觉
- 纯 Acting 缺规划 → 无法处理多步依赖
- 文本格式脆弱 → 现代实现改用 tool use API 的结构化输出
- 长任务上下文爆炸 → 引出 Phase 2 的 context 管理

### 2. Reflexion: Language Agents with Verbal Reinforcement Learning

- arXiv 2303.11366
- **优先级**：★★★★☆
- **读什么**：自我批判如何提升成功率；对 Runtime 状态模型的要求

带着问题读：

1. 反思结果存在哪里？对状态模型提出什么新要求？
2. 反思会让 token 成本涨多少？什么场景值得？
3. 如果反思本身出错（错误地否定了正确答案）怎么办？

### 3. Anthropic：Building Effective Agents

- anthropic.com/engineering/building-effective-agents
- **优先级**：★★★★★ 必读（工程视角，比论文更实用）
- **读什么**：workflow 与 agent 的区分；何时**不该**用 agent

核心观点（值得背下来）：

> 大多数场景用**确定性 workflow** 就够了，只在任务需要动态决策与容错时才用 agent。

这个判断力在面试中极其加分——展示你不是「拿着锤子找钉子」。

### 4. Tool Use / Function Calling API 规范

- Anthropic tool use 文档 + OpenAI function calling 文档
- **优先级**：★★★★★ 必读（Lab 直接依赖）
- **读什么**：`tool_use` / `tool_result` 的配对规则；parallel tool calls；schema 定义

**重点看 `tool_use_id` 的配对要求**——Lab Step 3 最常见的 400 错误就在这。

### 5. 源码阅读：挑一个读 Loop 部分

三选一，**只读循环调度那部分**，不要通读整个仓库：

| 项目 | 读什么 | 语言 |
|------|--------|------|
| LangGraph | `pregel/` 的循环与 checkpoint 机制 | Python |
| Eino（字节） | Go 实现的编排，风格更贴近你 | Go |
| smolagents | 极简实现，几百行看完 loop 全貌 | Python |

**推荐 smolagents 起步**（代码量小，能快速看清 loop 骨架），再看 LangGraph 的
checkpoint 设计（对应你的 Store 抽象）。

### 6. 可选：Temporal 的 Determinism 文档

- **优先级**：★★★☆☆（Phase 3 才深入，Phase 1 先建立概念）
- **读什么**：为什么 workflow 代码必须确定性；replay 如何工作

提前读的好处：理解「event sourcing + replay」在工业级引擎里怎么落地，
Phase 1 讲 Snapshot vs Event Sourcing 时能引用真实系统。

## 三、笔记模板

每篇读完写一份，放 `notes/reading-<slug>.md`：

```markdown
# <标题>

## 解决什么问题（一句话）

## 核心方法（3-5 条）

## 对 Agent Runtime 的启示
> 这是关键部分：论文观点 → 我的 Runtime 该怎么设计

| 论文观点 | 我的设计决策 |
|---------|------------|
|         |             |

## 局限与批判
> 面试官问「你觉得有什么问题」时的弹药

## 我会怎么改进

## 关联
- 对应本仓库哪一节：
- 引出哪个后续问题：
```

## 四、Phase 1 阅读进度

| 材料 | 一遍 | 二遍 | 三遍 | 笔记 |
|------|:----:|:----:|:----:|:----:|
| ReAct | ☐ | ☐ | ☐ | ☐ |
| Reflexion | ☐ | ☐ | ☐ | ☐ |
| Building Effective Agents | ☐ | ☐ | ☐ | ☐ |
| Tool Use API 规范 | ☐ | ☐ | — | ☐ |
| 源码（smolagents） | ☐ | ☐ | — | ☐ |
| Temporal Determinism（可选） | ☐ | — | — | ☐ |

## 五、别做的事

- ❌ 收藏 50 篇论文然后一篇不读 —— 上面 4 篇必读读完比收藏 50 篇有用
- ❌ 逐字读完整篇 —— 用三遍读法，abstract + 图表就能拿到 70% 信息
- ❌ 只读不写 —— 不写「对我的设计的启示」，读了等于没读
- ❌ 追最新论文 —— Phase 1 要的是**基础范式**，不是 SOTA
