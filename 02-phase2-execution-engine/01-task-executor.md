# Task Executor

## 1. 任务不是一句 prompt

示例任务：

```json
{
  "task": "Generate weekly report",
  "steps": [
    "collect data",
    "analyze",
    "write"
  ]
}
```

Runtime 负责：

1. 创建任务
2. 执行步骤
3. 保存状态
4. 失败重试
5. 输出结果

## 2. 最小执行模型

```go
type Task struct {
    ID    string
    Name  string
    Steps []Step
}

type Step struct {
    ID     string
    Name   string
    Status string
    Output any
}

func (e *Executor) Run(ctx context.Context, task *Task) error {
    for i := range task.Steps {
        step := &task.Steps[i]
        step.Status = "running"
        out, err := e.runStep(ctx, task, step)
        if err != nil {
            step.Status = "failed"
            return err
        }
        step.Output = out
        step.Status = "done"
        e.store.Save(task)
    }
    return nil
}
```

## 3. 调度关注点

| 点 | 说明 |
|----|------|
| 顺序 / 并行 | 步骤依赖图 |
| 重试 | 次数、退避、可重试错误分类 |
| 超时 | step timeout / task timeout |
| 幂等 | 同 step 重跑是否安全 |
| 取消 | context cancel 传播 |

## 4. 练习

1. 实现顺序执行器
2. 给 step 增加 maxRetries
3. 把任务状态写入本地 JSON 文件（模拟 checkpoint）
