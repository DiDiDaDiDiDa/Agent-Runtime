# Phase 1 Lab：最小 Agent Runtime

配套文档：[../../01-phase1-basics/05-lab-minimal-runtime.md](../../01-phase1-basics/05-lab-minimal-runtime.md)

## 这个骨架是什么

**样板代码已写好，核心逻辑留给你。** 测试是红的，你的任务是让它们变绿（TDD）。

```bash
make progress   # 看整体进度
```

当前状态：**6/42 通过**（那 6 个测的是已提供的样板）。

## 为什么这样设计

| 已提供 | 留给你 |
|--------|--------|
| 类型定义、接口、Mock 工具 | 状态迁移白名单 |
| MemStore、MapRegistry | 错误分类函数 |
| CLI、计算器工具、报告输出 | 退避计算 |
| 全部测试用例 | 停滞检测 |
| 进度脚本 | **幂等工具执行** |
| | **核心循环** |
| | **崩溃恢复** |

样板代码不是学习目标，它只是摩擦。真正长本事的是右边那列 —— 尤其加粗的三项。

## 实现顺序

严格按 `make progress` 的分组顺序，每组全绿再进下一组。

```text
step1  transition.go   状态迁移      ← 从这里开始
step1  errors.go       错误分类
step2  retry.go        退避计算
step2  detector.go     停滞检测
step2  executor.go     幂等执行      ← 关键
step2  loop.go         核心循环      ← 核心
step4  loop.go         崩溃恢复      ← 高潮
```

`step3`（接真实 LLM）不在测试覆盖内，见文档 §4，需要 API key。

## 常用命令

```bash
make progress          # 进度总览（推荐）
make test              # 常规 go test（遇 panic 会中止）
make test-race         # 竞态检测
make run               # 跑 mock demo，零成本
go test ./runtime -run '^TestLoop_HappyPath$' -v    # 单点调试
```

## 目录

```text
.
├── main.go            CLI 入口（已提供）
├── tools.go           echo / calculator 工具（已提供）
├── progress.sh        进度脚本
└── runtime/
    ├── types.go       类型定义（已提供）
    ├── state.go       AgentState 三层模型（已提供）
    ├── store.go       Store 接口 + MemStore（已提供）
    ├── tool.go        ToolSpec + Registry（已提供）
    ├── planner.go     Planner 接口 + Mock（已提供）
    ├── transition.go  ← TODO step1
    ├── errors.go      ← TODO step1（AsRuntimeError）
    ├── retry.go       ← TODO step2（Backoff）
    ├── detector.go    ← TODO step2
    ├── executor.go    ← TODO step2 + step4
    ├── loop.go        ← TODO step2 + step4
    └── *_test.go      测试（已提供，别改）
```

## 规则

1. **别改测试**。测试是规格。如果你觉得测试错了，先确认是不是自己理解偏了。
2. **一次只做一个 TODO**。让对应测试变绿，再动下一个。
3. **panic 换成实现**。每个桩函数都有 `panic("TODO(...)")`，注释里写了实现要点。
4. **卡住时回文档**。每个 TODO 都标了对应的文档章节。

## 两个已经帮你踩过的坑

写 `progress.sh` 时踩的，记下来：

**1. 别用 `GROUPS` 当 bash 变量名**

它是 bash 内置只读数组，存当前用户的组 ID。赋值会被**静默忽略**，
然后你的数组里全是 `20 501 12 80 ...` 这种 GID。

**2. `go test -run` 匹配不到测试时退出 0**

```bash
go test ./runtime -run '^NoSuchTest$'; echo $?   # → 0
```

只看退出码会得到假绿。`progress.sh` 里改成校验输出含 `--- PASS: <name>`，
并把「测试不存在」单独报出来。

这两个坑本质是同一类问题：**把「没报错」当成「成功」**。
写 Runtime 时同样的错误会出现在「工具没抛异常就当它成功了」上。

## 完成标准

- [ ] `make progress` → 42/42
- [ ] `make test-race` 无竞态
- [ ] `go vet ./...` 干净
- [ ] 能对着代码讲 15 分钟设计决策
- [ ] 闭卷复现 50 行核心 loop
