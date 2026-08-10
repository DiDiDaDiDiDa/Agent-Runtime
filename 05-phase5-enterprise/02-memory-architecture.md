# Memory Architecture

## 1. 企业分层

```text
Short Memory          # 当前 step 工作集
    ↓
Conversation Memory   # 会话历史
    ↓
Long Memory           # 跨会话用户/项目记忆
    ↓
Knowledge Base        # 组织知识（文档/FAQ/代码）
```

## 2. 技术选型

| 层 | 常见技术 |
|----|----------|
| Short / Conversation | Redis / PG |
| Long Memory | PG + Vector |
| Knowledge Base | Vector DB + 文档解析管线 |

## 3. 读写路径

```text
Write path:
  event → normalize → store → embed(async) → index

Read path:
  query → retrieve topK → rerank → budget fit → inject prompt
```

## 4. 风险

- 记错（hallucinated memory）
- 隐私与租户隔离
- 过期与遗忘策略
- 检索噪声导致工具乱调

## 5. 练习

为 Mini Runtime 设计 memory 表结构（SQL 草案）并写清 TTL 策略。
