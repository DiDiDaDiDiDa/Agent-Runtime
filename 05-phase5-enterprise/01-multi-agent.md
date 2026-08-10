# Multi Agent

## 1. 典型拓扑

```text
Manager Agent
       |
----------------
|      |       |
Coder  Research Tester
```

## 2. 关键问题

| 问题 | 设计点 |
|------|--------|
| 如何分工 | role / capability registry |
| 如何通信 | message bus / direct call / shared state |
| 如何委派 | task handoff 协议 |
| 如何避免死循环 | 步数/预算/仲裁 |
| 如何追责 | 每步记录 actor |

## 3. 通信模式

1. **中心化 Manager**：简单，易成瓶颈
2. **对等消息**：灵活，难控
3. **共享黑板（shared state）**：适合协作写作/分析

企业建议：先中心化，再按场景拆分。

## 4. 练习

设计一个「写代码 + 单测」双 Agent：

- Manager 拆任务
- Coder 产出代码
- Tester 跑测试并反馈
- 最多 3 轮迭代
