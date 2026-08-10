# DAG 执行

## 1. 示例图

```text
          Start
            |
       Analyze Data
        /         \
     Chart       Report
        \         /
          Finish
```

## 2. Runtime 职责

- 节点调度（按依赖就绪执行）
- 状态保存
- Retry
- 失败策略（fail-fast / continue）
- 并行度控制

## 3. 与 ReAct 的差别

| 维度 | ReAct | DAG Workflow |
|------|-------|--------------|
| 控制流 | LLM 动态决定 | 预定义图 |
| 可预期性 | 较低 | 高 |
| 审计 | 难 | 易 |
| 适合 | 探索性任务 | 企业固定流程 |

企业实践常是混合：

- Workflow 做骨架
- 节点内部可用 LLM / ReAct

## 4. 练习

1. 用邻接表表示上面的 DAG
2. 写拓扑执行器（就绪节点可并行）
3. 给 Chart 节点模拟失败并重试 2 次
