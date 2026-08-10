# Context Management

## 1. 为什么这是 Runtime 核心能力

LLM 最大硬约束之一：**Context Window**。

Runtime 必须管理：

- Message 历史
- 历史压缩
- Summary
- Retrieval（相关片段召回）

## 2. 100 轮对话压缩路径

```text
Old messages
    ↓
Summarizer
    ↓
Compressed Memory
    ↓
LLM
```

可选策略：

| 策略 | 优点 | 风险 |
|------|------|------|
| 截断最早消息 | 简单 | 丢关键上下文 |
| 滑动窗口 | 实现快 | 长程依赖丢失 |
| 分层 Summary | 信息密度高 | summary 失真 |
| 检索增强 | 可扩展 | 检索质量依赖 embedding |

## 3. 与你现有能力的结合

你已有/可做：

- **Prompt Compressor**
- **Semantic Cache**

结合点：

```text
Request
  → Semantic Cache hit? return
  → Build context (retrieve + compress)
  → LLM
  → Write memory / cache
```

这是「Gateway 能力」向「Runtime 能力」升级的关键抓手。

## 4. 设计清单

- [ ] Token 预算如何分配（system / memory / tools / user）
- [ ] 何时触发压缩
- [ ] Summary 是否版本化
- [ ] Tool result 是否单独裁剪
- [ ] 如何评估压缩后的任务成功率

## 5. 练习

1. 给 messages 做 token 粗估
2. 超过阈值时自动 summary 前 N 轮
3. 记录压缩前后 token 数，做简单指标
