# 架构与扩展

## 调用路径

```mermaid
flowchart TD
    Host[宿主] --> Agent[Agent.Chat / Agent.Start]
    Agent --> Prompt[提示词与会话记忆]
    Prompt --> Decision[可选的状态估计与策略选择]
    Decision --> Loop[模型与工具循环]
    Loop --> Review[结果评估与人工反馈]
    Review --> Stats[按身份和场景保存的策略统计]
    Stats --> Decision
    Loop --> Registry[授权工具]
    Loop --> Peer[同伴路由]
    Loop --> Skill[隔离技能]
    Agent --> Tasks[任务引擎]
    Tasks --> Loop
    Tasks --> Events[进度与状态事件]
    Host -->|Respond / Cancel| Tasks
```

| 包 | 职责 | 扩展方式 |
| --- | --- | --- |
| identity、config | 身份和能力清单 | 宿主从可信配置装配 Agent |
| agent | 消息组装、循环、能力校验和暂停恢复 | 使用 Chat、Run、Start、Receive |
| communication | 同一所有者下按分身路由 | 实现 Messenger，或注册 Router 处理器 |
| model、prompt | 推理和系统指令 | 实现 Model、Provider |
| tool、skill | 显式工具注册、Markdown 技能解析 | 注册 Handler，传入 fs.FS |
| task、interaction、event | 后台调度、人工输入和事件 | 提交 Step，订阅方按序读取 Events |
| memory | 对话历史与长期笔记 | 实现 Store，或选择内存和文件存储 |

启用自适应模式时，每个新请求在读取记忆后做一次决策。暂停恢复沿用原决策，隔离技能不会额外记分。详见[自适应分身指南](adaptive.md)。

## 身份和状态

OwnerID 标识所有者。AgentID 标识该所有者下的分身实例。Role 仅描述角色。同角色的不同实例应使用不同的 AgentID。默认 Router 只允许同一所有者内通信，双方的 Policy.Peers 均须授权。同步调用链最多 8 个分身，出现重复节点时终止。

前台会话以所有者、分身、会话三元组索引。后台任务有独立的 task: 会话。同伴回复使用 peer: 会话，关联发送者、原始会话和任务。会话记忆仅追加成功轮次的输入和最终回复。SetNote 由宿主显式调用，笔记按所有者与分身共享。使用提示词中的 {{.Note}} 引用笔记。宿主决定保存期限，并负责裁剪过长的历史。

## 后台任务

Agent.Start 创建后台执行实例。默认沿用前台分身的模型与授权。设置 Agent.Worker 可以指定同一所有者下的独立后台分身，使用独立的提示词、模型和工具清单，仍由前台分身的 Tasks 引擎调度。引擎拥有其生命周期，提交方结束请求不会取消任务。用 Cancel 显式取消，或在 Options 中设置 Timeout。引擎按原始身份三元组与非空 Key 去重，终态仍保留对应关系。重复提交同一 Key 返回原任务 ID。不同目标应使用不同的 Key。

每个任务使用独立消息列表、轮次计数和授权工具副本。yield 与 receipt 保存待响应的调用 ID 后退出工作线程。计时结束或 Respond 验证通过后，运行时将结果接回对应的调用并继续下一轮。恢复不会重放前面已经执行的工具。Wait 返回终态或待人工输入状态，调用方须检查 Status 和 Error。

- 任务状态依次经过 pending、running，可进入 waiting 或 awaiting_input，再次进入 pending。完成、失败、取消和超时均为终态。
- 低层 Engine.Submit 可给幂等 Step 配置 MaxRetries 和 RetryDelay。模型循环可能产生外部副作用，Agent.Start 禁止自动重试。
- 任务记录以及暂停点保存在当前进程。关闭引擎会取消未完成任务并等待工作线程退出。上下文取消无法撤销已发生的外部操作。
- Events 返回按任务递增的序号和状态快照。只将必要信息写到进度字段。引擎和文件记忆均面向单进程。

## 自定义工具

```go
registry := new(tool.Registry)
err := registry.Register(model.Definition{
    Name: "trim", Description: "Trim surrounding spaces.",
    Parameters: json.RawMessage(`{"type":"object","properties":{"text":{"type":"string"}},"required":["text"]}`),
}, func(ctx context.Context, scope identity.Scope, raw json.RawMessage) (string, error) {
    var args struct { Text *string `json:"text"` }
    if err := json.Unmarshal(raw, &args); err != nil { return "", err }
    if args.Text == nil { return "", errors.New("missing text") }
    return strings.TrimSpace(*args.Text), nil
})
if err != nil { return err }
a.Tools = registry
a.Policy.Tools = []string{"trim"}
```

模型的工具声明用于提示参数格式。实际调用仍需在 Handler 中校验。不要将工具执行权限交给提示词控制。

## 自定义技能

从可信文件系统加载 `<name>/SKILL.md`，名称限制为英文字母、数字、下划线与连字符。示例见 [revise](../examples/human-approval/revise/SKILL.md)。通过 embed.FS 可以将技能和应用一起编译。技能声明的工具必须属于宿主允许的集合。load_skill 只修改当前轮次的可用工具，exec_skill 只向子循环传入该技能正文和显式输入。隔离范围为模型消息和工具可见性，共用宿主进程和底层模型，不能用于执行不可信代码。
