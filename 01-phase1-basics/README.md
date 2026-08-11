# Phase 1：Agent Runtime 基础

> 目标不是「读完」，是**能讲清 + 能写出 + 能答上**。

## 一、能力判定（学完自测）

不用「我学了什么」衡量，用下面三条：

| 维度 | 判定标准 |
|------|----------|
| 能讲清 | 白板上 10 分钟画出 Agent Loop + 状态机，并说明每步 Runtime 职责 |
| 能写出 | 不依赖 LangChain，用 Go 写出可跑、可恢复的最小 Runtime |
| 能答上 | 回答「进程崩了怎么恢复」「怎么防死循环」「取消如何幂等」 |

三条都满足才进 Phase 2。达不到就补，不要赶进度。

## 二、前置知识（你已具备）

- Go 并发：goroutine / channel / `context.Context`
- 状态机与事件驱动
- K8s 控制器 reconcile 思想 ← **这是最大的迁移优势**
- HTTP 中间件链、重试与超时

结论：你不是从零学 Agent，你是把**已有的 Runtime 工程经验**映射到 LLM 场景。

## 三、内容地图与依赖顺序

```text
01-agent-loop         执行模型：循环怎么转
      ↓
02-agent-state        状态模型：循环靠什么记住上下文
      ↓
03-lifecycle          生命周期：谁管创建/暂停/取消/回收
      ↓
04-error-and-recovery 异常路径：失败、重试、幂等、崩溃恢复
      ↓
05-lab-minimal-runtime 动手：把上面四个拼成能跑的东西
      ↓
06-self-check         自测与面试题
07-reading-notes      精读清单与笔记法
```

严格按顺序。跳着看会导致 Lab 写不出来。

## 四、时间安排（14 小时 / 建议 2 周）

原方案 10 小时偏乐观——加了 Lab 与异常路径后按 14 小时算。

| 场次 | 内容 | 时长 | 产出 |
|------|------|------|------|
| S1 | 01 Agent Loop + 精读 ReAct | 3h | Loop 手绘图 + ReAct 笔记 |
| S2 | 02 Agent State | 2.5h | `AgentState` 结构体 + 迁移表 |
| S3 | 03 Lifecycle | 2h | 含 Cancelled/Paused 的状态机图 |
| S4 | 04 异常与恢复 | 2.5h | 重试策略表 + 幂等方案 |
| S5 | 05 Lab Step 1-2 | 2h | 能跑的 mock loop |
| S6 | 05 Lab Step 3-4 | 3h | 接真实 LLM + checkpoint 恢复 |
| S7 | 06 自测 + 复盘 | 1h | 自测得分 + 薄弱点清单 |

每场结束后在 `notes/` 下写一份日志，用 `notes/template-daily.md`。

## 五、Phase 1 交付物清单

- [ ] `labs/phase1-mini-loop/` 可运行 Go 代码
- [ ] Agent Loop 状态机图（手绘或 Mermaid，含异常路径）
- [ ] `AgentState` 合法迁移表
- [ ] ReAct 论文精读笔记（含「哪里能改进」的批判性观点）
- [ ] 自测 15 题得分 ≥ 12
- [ ] 能对着空白编辑器复现 50 行核心 loop

## 六、常见误区（先避坑）

| 误区 | 纠正 |
|------|------|
| 学 Agent = 学 LangChain API | 框架会过时，Runtime 原理不会 |
| 只跑 happy path | 面试与生产的价值全在异常路径 |
| 状态存内存就行 | 无法恢复的 Runtime 不是 Runtime |
| Loop 无限跑 | 必须有 step 上限、token 上限、超时 |
| 抄现成代码 | 抄完就忘，必须闭卷复现一次 |
