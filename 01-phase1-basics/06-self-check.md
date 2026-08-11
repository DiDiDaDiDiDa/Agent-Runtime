# Phase 1 自测与面试题

## 使用方法

**闭卷**。先自己答，再翻答案。答对 12/15 以上才进 Phase 2。

---

## 一、概念自测（15 题）

### Q1. Agent Loop 与 K8s Reconcile Loop 的本质区别是什么？

<details><summary>答案</summary>

结构同构（读期望态 → 比对实际态 → 执行动作 → 循环），关键差异在**决策逻辑的性质**：

- Controller：确定性代码，同样输入必然同样输出
- Agent：概率性模型，同样输入可能不同输出，且可能输出非法内容

因此 Agent Runtime 必须额外做：步数上限、循环停滞检测、输出 schema 校验、成本预算。
</details>

### Q2. 为什么 LLM 不是 Runtime？

<details><summary>答案</summary>

LLM 只做一件事：给定状态，输出「下一步该做什么」。它无状态、不执行、不调度。

Runtime 负责：组装上下文、调用模型、执行工具、写回状态、持久化、限额、恢复、可观测。

混淆两者是典型的应用层视角。
</details>

### Q3. 列出 Agent Loop 至少 6 种退出条件。

<details><summary>答案</summary>

正常完成（final answer）、步数超限、token 超限、墙钟超时、用户取消、
不可恢复错误（重试耗尽）、停滞循环检测。
</details>

### Q4. 三层状态模型是怎么划分的？依据是什么？

<details><summary>答案</summary>

- L1 对话层（messages/observations）：只增不改、体积大
- L2 执行层（status/step/version）：高频变更、体积小、需强一致
- L3 元数据层（tokens/cost/trace）：审计计费、写多读少

依据：**变更频率 + 持久化需求**。混在一起会导致每步 checkpoint 写全量对话历史。
</details>

### Q5. 状态迁移的三条铁律？

<details><summary>答案</summary>

1. 终态（completed/failed/cancelled）不可迁出
2. 任意非终态都能进 failed/cancelled
3. 非法迁移返回错误，不静默忽略
</details>

### Q6. Snapshot 与 Event Sourcing 的取舍？生产怎么选？

<details><summary>答案</summary>

Snapshot：恢复快、实现简单，但写放大、丢失过程细节。
Event Sourcing：完整审计、支持时间旅行、写入小且顺序，但恢复需重放、schema 要版本化。

生产用**混合**：事件流做真相源 + 定期快照加速恢复 + Redis 热态服务查询。
恢复 = 读最近快照 + 重放之后事件。这是 Temporal 的思路。
</details>

### Q7. 为什么 Tool 执行错误要写回 state 而不是直接返回错误？

<details><summary>答案</summary>

Agent Runtime 的核心哲学：**模型是会犯错的组件，Runtime 提供可纠正的反馈回路**。

工具名拼错、参数 schema 不符、工具 5xx —— 把错误作为 observation 喂回模型，
它下一轮能自己改对。直接 return error 会让本可自愈的问题变成 run 失败。
</details>

### Q8. `Retryable` 与 `FeedToModel` 为什么是两个独立维度？举例。

<details><summary>答案</summary>

- LLM 429：Retryable ✅，FeedToModel ❌（Runtime 自己退避，模型无需知道）
- 鉴权失败：Retryable ❌，FeedToModel ✅（模型应告知用户无权限，重试无意义）
- Tool 未知：两者都 ✅
- token 超限：两者都 ❌

正交的两个决策：谁来处理（Runtime vs 模型）、能否重试。
</details>

### Q9. 为什么必须「先写 pending，再执行工具」？

<details><summary>答案</summary>

Write-ahead log 思路。若先执行后记录，崩溃时完全不知道工具是否已执行过，
恢复时只能二选一：要么重复执行（可能重复转账），要么跳过（可能丢失操作）。

先写 pending 后，恢复时能识别出「这个工具处于状态不明的 pending 态」，
再根据工具的幂等声明选择策略。
</details>

### Q10. pending 状态的工具，恢复时怎么处理？

<details><summary>答案</summary>

取决于工具**声明**的性质：

- 只读/幂等（查天气）→ 直接重试
- 写但支持幂等键（支付 API）→ 带同一 idempotency_key 重试
- 写且不幂等（发邮件、旧转账接口）→ 不能重试，转人工或标记失败

关键：幂等性不是 Runtime 能猜的，必须由工具在 `ToolSpec` 里声明。
</details>

### Q11. 停滞循环的三种病态及检测方法？

<details><summary>答案</summary>

1. 完全重复：反复同一工具同一参数 → `(name, argsHash)` 窗口计数
2. 交替震荡：A→B→A→B → 检测调用序列周期性
3. 无进展：每步换参数但都失败 → 连续 N 步无成功 observation

处理分级：① 注入提示让模型自纠 → ② 换模型/换策略 → ③ 终止并返回部分结果。
直接跳到 ③ 太粗暴。
</details>

### Q12. Run 级与 Step 级生命周期的区别？为什么必须分开？

<details><summary>答案</summary>

Run：分钟~小时，管持久化/恢复/取消/TTL，类比 Pod。
Step：秒~分钟，管超时/重试/幂等，类比单次 HTTP 请求。

必须分开因为**超时策略不同**：Run 超时 30min，Step 超时 60s。
一个 Step 卡住不该拖死整个 Run，而该失败重试或换策略。
</details>

### Q13. 分布式取消为什么要 DB 标记 + pub/sub 双机制？

<details><summary>答案</summary>

- pub/sub：实时（秒级），但消息可能丢、worker 可能刚重启
- DB 标记：兜底可靠（每步轮询能发现），但有最多一步的延迟

单用 pub/sub 会漏（丢消息 = 永远取消不掉），单用轮询太慢。双写互补。
</details>

### Q14. `Cancel` 一个已完成的 run，应该返回什么？为什么？

<details><summary>答案</summary>

返回 **nil（成功）**，不报错。

用户调 Cancel 的意图是「让它别跑了」，run 已完成时这个意图已满足。
报错会让调用方困惑并可能触发无意义的重试。这是幂等设计的一部分。
</details>

### Q15. 孤儿 run 怎么检测？为什么 `waiting_tool` 态不能盲目重试？

<details><summary>答案</summary>

检测：worker 定期更新 `heartbeat_at`，扫描任务找 `status IN (非终态)
AND heartbeat_at < now() - 60s` 的 run。

`waiting_tool` 不能盲目重试因为工具可能已执行并产生副作用（钱已转出）。
必须先查 ToolExecLog 确认执行状态，再按幂等声明决策。
</details>

---

## 二、高频面试题（8 题 + 回答框架）

### 面试题 1：「介绍一下你对 Agent Runtime 的理解」

**回答框架**（3 层，控制在 3 分钟）：

1. **定位**：Agent Runtime 是 LLM 应用的执行引擎，类比 JVM 之于 Java、
   kubelet 之于容器。它把「一次模型调用」变成「有状态、可恢复、可观测的执行过程」。
2. **职责**：循环调度、状态持久化、工具执行与隔离、资源限额、异常恢复、可观测。
3. **与框架的关系**：LangGraph/AutoGen 是 Runtime 的一种实现，我关注的是它们
   底层解决的问题——因为框架会换，问题不变。

**别踩的坑**：一上来讲「我用过 LangChain 的 AgentExecutor」。

### 面试题 2：「Agent 跑到第 40 步进程崩了，怎么恢复？」

**回答框架**：

1. **前提**：每步 checkpoint（状态落盘），否则无从恢复
2. **检测**：心跳超时扫描出孤儿 run
3. **恢复决策**：看崩溃时停在哪个状态
   - `planning` → 直接重跑（LLM 调用无副作用）
   - `waiting_tool` → 查 ToolExecLog，按工具幂等声明决策
4. **防重复**：ToolCallID 作幂等键 + write-ahead 的 pending 记录
5. **兜底**：恢复次数超阈值判定为确定性 bug，标记失败转人工

加分：主动提「恢复的前提是工具幂等，这必须由工具声明而非 Runtime 猜测」。

### 面试题 3：「怎么防止 Agent 死循环烧钱？」

**回答框架**——分四层防御，别只答「加个计数器」：

| 层 | 手段 |
|----|------|
| 硬限额 | maxSteps、maxTokens、墙钟超时 |
| 行为检测 | 停滞检测（重复调用、无进展） |
| 成本预算 | 单 run 成本上限 + 租户级配额 |
| 事后 | 成本归因看板，识别异常 pattern 并调策略 |

加分：给出成本推演——「50 步 × 每步 2k token × $3/M ≈ $0.3/run，
1000 run/天 = $300/天，所以配额必须在入口就卡」。

### 面试题 4：「LLM 输出了不存在的工具名，你怎么处理？」

**这题在筛「有没有真做过」。**

答：不 return error，而是构造 observation 喂回模型：
```json
{"error": "unknown tool 'weather_qeury'. Available: weather_query, search"}
```
把可用工具列表一起给，模型下一轮通常能自纠。

延伸：更好的做法是用 tool use API 的 constrained decoding，
从源头保证工具名合法——但仍需兜底，因为参数值仍可能不合法。

### 面试题 5：「你的 Runtime 怎么做多租户隔离？」

**回答框架**（Phase 1 只需讲到设计意识）：

- **数据面**：state 带 `tenant_id`，所有查询强制带租户条件
- **资源面**：租户级 token 配额、并发 run 上限、工具白名单
- **执行面**：工具沙箱（不同租户不能读彼此的文件/DB）
- **成本面**：按租户归因 token 与 cost

诚实说明：「Phase 1 的 Lab 是单机单租户，多租户是我下阶段要做的」。

### 面试题 6：「Snapshot 还是 Event Sourcing？」

见 Q6。补一句判断标准：
**「有合规审计要求 → 必须 event sourcing；纯内部工具 → snapshot 够用」**。
不要无脑推荐复杂方案。

### 面试题 7：「你的 Gateway 经验和 Agent Runtime 有什么关系？」

**这是你的主场，必须答得漂亮。**

| Gateway 能力 | 映射到 Runtime |
|-------------|---------------|
| 路由 + 负载均衡 | 多模型路由、按任务选模型 |
| 限流 + 熔断 | 租户配额、工具级熔断 |
| 重试 + fallback 链 | LLM 降级链（主→备→小模型） |
| 中间件链 | Tool 拦截器（鉴权/审计/超时） |
| 可观测 | Trace 串联 Run→Step→LLM/Tool |

结论句：「Agent Runtime 在我看来是**有状态的 Gateway**——
Gateway 处理无状态请求，Runtime 处理跨多次调用的有状态过程。」

### 面试题 8：「LangGraph / Temporal / 自研，怎么选？」

**回答框架**（展示判断力而非偏好）：

- 快速验证产品假设 → LangGraph（生态好、上手快）
- 需要长时运行 + 强一致 + 已有 Temporal 基建 → Temporal
- 有特殊需求（自定义调度、极致成本控制、深度嵌入现有架构）→ 自研核心 + 复用组件

加分：「我倾向不自研持久化引擎（Temporal 已经很成熟），
但会自研 Agent 语义层——因为 Agent 的状态模型与重试语义有特殊性」。

---

## 三、Red Flag 自查

这些回答会暴露「只会用框架」：

| ❌ 说法 | ✅ 改成 |
|---------|--------|
| 「LangChain 会帮我管状态」 | 「状态模型我分三层，L2 高频小写入放 Redis…」 |
| 「加 try-catch 就行」 | 「失败分 6 类，其中模型输出错误要喂回模型…」 |
| 「设个超时」 | 「Run 级和 Step 级超时要分开，因为…」 |
| 「存数据库里」 | 「真相源用 PG，热态用 Redis，恢复走快照+重放」 |
| 「重试三次」 | 「按错误类型分策略，带 jitter，且要有 run 级重试预算」 |

## 四、得分记录

| 日期 | 概念题得分 | 薄弱点 | 复习计划 |
|------|-----------|--------|---------|
|      | /15       |        |          |
|      | /15       |        |          |
