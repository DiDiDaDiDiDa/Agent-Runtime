# LangGraph

## 1. 为什么重点学

LangGraph 把 Agent 执行表达为 **StateGraph**：

- Node：计算单元
- Edge：转移
- State：共享状态
- Checkpoint：可恢复

这比「纯链式 call」更接近 Runtime 思想。

## 2. 最小图结构（概念）

```python
graph.add_node("planner", planner)
graph.add_node("executor", executor)
graph.add_edge("planner", "executor")
```

理解重点不是 API 记忆，而是：

1. 状态如何在节点间流动
2. 条件边如何做分支
3. checkpoint 如何支持 interrupt / resume
4. 人机协同节点如何插入

## 3. 学习任务

- [ ] 跑通官方最小示例
- [ ] 增加一个 tool node
- [ ] 增加一个 human approval 中断点
- [ ] 记录：State 字段如何演化

## 4. 映射到你自己的 Runtime

| LangGraph | 你的 Go Runtime |
|-----------|-----------------|
| State | AgentState |
| Node | Step Handler |
| Edge | Transition |
| Checkpoint | Store.Save |
| Interrupt | WaitingApproval |
