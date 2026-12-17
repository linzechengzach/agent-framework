# 自适应分身指南

## 三种体验方式

1. [自动评分与协作](../examples/adaptive-review/main.go)演示固定需求、策略调整和跨任务复用。评分函数比较输出和预期文本。
2. [人工打分](../examples/feedback/main.go)让你决定哪种输出更适合自己。每轮只允许一次有效反馈，跳过评分的记录不计入均值。
3. [模拟对话](../examples/self-play/main.go)在训练样本上收集反馈，再回到独立的测试问题上复测。示例规则和模型函数是受控测试用的替身，无法用来估计真实产品效果。

### 动手试一次人工评分

在仓库根目录执行。以下命令在子 Shell 中使用全新的临时目录，已有记录不会影响示例。

```sh
(
  unset LLM_BASE_URL LLM_MODEL LLM_API_KEY
  export AGENT_FEEDBACK_PATH="$(mktemp -d)/feedback.json"
  printf '读书计划\n0\n\n' | go run ./examples/feedback
  printf '读书计划\n1\n\n' | go run ./examples/feedback
  printf '出行计划\n1\n\n' | go run ./examples/feedback
)
```

第一次两种策略都没有记录，按声明顺序选择 brief。给出 0 分后，尚未尝试的 steps 以初始分 0.5 胜出。给 steps 打 1 分后，第三次运行会看到「策略 steps，已评分样本 1」。只有反馈统计跨进程保留，示例的会话记忆随进程退出而结束。

## 在已有 Agent 上启用

先按 [README](../README.md#嵌入已有项目) 创建分身 `a`。下例适用于返回 error 的宿主函数，使用模块下的 adaptive、mind、strategy 和 learning 包。完整可编译版本见 [feedback](../examples/feedback/main.go)。

```go
store, err := learning.Open("data/feedback.json")
if err != nil { return err }
a.Adaptive = &adaptive.Loop{
    Policy: "format-v1",
    Estimate: mind.ModelEstimator{Model: a.Model},
    Store: store,
    Bucket: func(s mind.State) string {
        if s.Confidence < 0.5 { return "uncertain" }
        return "clear"
    },
    Actions: []strategy.Action{
        {Name: "clarify", Instruction: "先问一个澄清问题。", Tools: []string{},
            Eligible: func(s mind.State) bool { return s.Confidence < 0.5 }},
        {Name: "brief", Instruction: "用一句话回答。", Tools: []string{},
            Eligible: func(s mind.State) bool { return s.Confidence >= 0.5 }},
        {Name: "steps", Instruction: "按步骤回答。", Tools: []string{},
            Eligible: func(s mind.State) bool { return s.Confidence >= 0.5 }},
    },
}
r, err := a.Run(ctx, "thread-1", "帮我规划一次读书分享")
if err != nil { return err }
if r.FeedbackError != nil { return r.FeedbackError }
// 在宿主确认评价者身份和记录归属后提交实际评分。
return store.Feedback(ctx, r.Record.Scope, r.Record.ID, score)
```

应用应把 `r.Reply` 展示给用户，把记录 ID 和作用域留在受信任的服务端。延迟反馈时使用新请求的上下文。评分只能由宿主提交。没有提供 `Evaluate` 时，成功执行会创建待评分记录。如果配置了 `Evaluate`，它会在完成时返回 0 到 1 的分数，此时无需再次调用 Feedback。拒绝无效值、重复评分和作用域不一致的请求。

## 每一轮发生什么

1. **获取证据。** 读入当前会话历史、长期笔记和本轮输入。可以用 `mind.Func` 实现规则，或用 `mind.ModelEstimator` 通过单独的无工具模型调用获取结构化结果。六个字段分别是信念、愿望、意图、接受度、推断置信度和情绪倾向。接受度与置信度取值 0 到 1，情绪倾向为 -1 到 1。缺失字段或越界值会中止本轮。状态属于推测，不能用作身份、权限或同意的证据。
2. **选定策略。** `Eligible` 先过滤不适用的候选，再比较同一个所有者、分身、策略版本和状态类别中的历史均分。只使用预定义的有限类别，不要把模型生成的原文用作 Bucket。策略名、含义或评分规则变化时，应更新 Policy 版本。
3. **执行。** 可信策略指令加入系统提示。推测状态以独立的非系统消息传入。策略的 Tools 留空为 nil 时继承原权限，显式设置空切片会禁用全部工具。技能声明的工具也必须考虑本轮限制。授权同伴和后台 Worker 使用各自的配置，授予委派能力前应检查接收方权限。
4. **评估。** `Agent.Run` 返回回复、状态估计、决策依据、执行记录及评分错误。只有正常完成的外层调用会进入评估。暂停后恢复沿用本次决策，技能内部不会重复记分。执行失败和取消不自动计入均分，因此策略均分不等同于端到端成功率。
5. **学习。** 每次有效评分更新该策略的样本数和均分。后续请求立即使用更新后的统计。基础模型参数不变。默认 `Exploration=0`，同分按配置顺序选择。正数启用 UCB，先尝试未使用的候选，再比较「均分 + 探索系数 × √(2 ln(总样本量 + 1) / 本策略样本量)」。建议只在受控测试中探索。

## 模拟、评估与记录

运行 `go run ./examples/self-play` 可看到以下结果。

```text
基线 | paragraph → paragraph | 成功 false | 最终分 0
训练 | paragraph → steps | 成功 true | 最终分 1
复测 | steps | 成功 true | 最终分 1
```

`simulation.Train` 使用宿主裁判对每轮结果打分，仅更新助手一侧，要求助手使用延迟评分模式。`simulation.Play` 关闭探索和反馈写入。两者均采用独立的临时会话记忆并禁用外部工具和后台任务。模型与宿主回调仍然会执行，可能产生网络费用。评估期间不要让其他训练进程或协程更改同一个策略库。用 `simulation.Summarize` 汇总完成率、平均轮数与最终分均值。

## 数据边界与错误处理

- 学习记录只包含标识、时间、策略类别、工具名称、模型轮数和评分。通过 `store.Export(w, scope)` 导出单个作用域的 JSON Lines。标识与类别仍可能敏感。不要把完整 Report 直接写入日志。
- `memory.Store` 独立保存历史。模型估计器会发送输入、历史和笔记给配置的模型，主模型也会收到推测状态。根据隐私要求选择本地估计器或可信服务。
- `learning.New()` 只保存在内存中。`learning.Open(path)` 每次更新会写入完整 JSON 快照并原子替换文件，适合单进程、小规模试验。同一路径只创建一个 Store。未实现自动过期或多进程同步。
- 评分或存储失败不会重放已经执行的工具。检查 `Report.FeedbackError`，或为 `Chat`、同伴调用和后台任务配置 `Loop.OnError`。需要给后台任务补评时，用 `task:<任务ID>` 作为会话 ID，通过 `Store.Records` 查询对应执行分身下的记录。
