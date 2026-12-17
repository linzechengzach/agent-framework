# Agent Framework

Agent Framework 是一个可嵌入 Go 应用的通用 AI 分身框架。它让分身根据当前需求选择策略，调用工具或与同伴协作，并根据应用评分或人工反馈改进下一次选择。原有的 `Chat`、`Start` 和人工审批仍可独立使用。

[自适应分身指南](docs/adaptive.md) · [部署指南](docs/deployment.md) · [架构与扩展](docs/architecture.md) · [示例源码](examples/)

## 本次更新 · 认知、决策、协作、执行、评估、学习

这一版在已有的协作和执行模块上，新增认知、决策、评估和学习能力。通过 [`adaptive.Loop`](adaptive/loop.go) 把六个环节串起来，分身就能根据反馈调整下一次行动。已有应用可以按分身启用这一功能，未配置 `Agent.Adaptive` 时仍沿用原有流程。

| 模块 | 代码入口 | 以精简通知为例 |
| --- | --- | --- |
| **认知** | [`mind.Estimator`](mind/state.go) | 根据对话和笔记估计用户的需求与意图。把推断当作待验证的假设，记录置信度。 |
| **决策** | [`strategy.Choose`](strategy/strategy.go) | 需求模糊时先澄清。需求明确后，根据历史评分选择直接改写或请同伴校对。 |
| **协作** | [`communication.Router`](communication/router.go) | 写作分身将草稿交给互相授权的校对分身，取回修改稿。 |
| **执行** | [`Agent.Run`](agent/adaptive.go) · [`Agent.Start`](agent/runtime.go) | 在授权范围内调用工具和技能，后台任务还可以暂停并等待人工确认。 |
| **评估** | [`adaptive.Evaluator`](adaptive/loop.go) · [`simulation.Play`](simulation/dialogue.go) | 检查文稿是否达到精简要求。也可以冻结策略，用独立样本复测。 |
| **学习** | [`learning.Store`](learning/store.go) · [`simulation.Train`](simulation/dialogue.go) | 将评分计入相同场景下的策略均分。下一次处理类似任务时，分身会参考这些结果。 |

**学习的范围**是应用预先定义的候选策略。反馈会改变选择策略的依据，基础模型权重和工具权限保持不变。当前调度器运行在单个 Go 进程内，分布式调度仍是后续目标。

## 快速体验 · 从直接交稿到协作校对

在项目根目录运行以下命令。需要 Go 1.23 或更高版本，默认示例无需模型密钥。

```sh
go run ./examples/adaptive-review
```

分身收到含糊的请求时先澄清。收到精简要求后，它第一次直接交稿，未通过检查。第二次它请校对分身协作。换一条新通知后，它会参考之前的反馈。

```text
1 | clarify | clarify | 历史样本 0 | 得分 1 | 你希望精简哪一段？
2 | shorten | direct | 历史样本 0 | 得分 0 | 读书会将会在周五举行。
3 | shorten | peer | 历史样本 0 | 得分 1 | 读书会将在周五举行。
4 | shorten | peer | 历史样本 1 | 得分 1 | 讲座将在周六举行。
```

[校对示例](examples/adaptive-review/main.go) 使用本地模拟模型和固定的评分规则。第二轮直接交稿得了 0 分，第三轮改用尚未尝试的同伴校对，得了 1 分。第四轮换了新文稿，分身仍选择校对，使用了第三轮积累的评分。

- **自己给分**　运行 `go run ./examples/feedback`。输入任务并给回答打 0 到 1 分。再次启动后，程序会读取已保存的评分。
- **比较学习前后**　运行 `go run ./examples/self-play`。观察基线、模拟训练和复测三个阶段，只有训练阶段会更新评分。

## 可以用它做什么

| 应用场景 | 框架如何配合 |
| --- | --- |
| 文稿协作 | 写作分身把草稿交给校对分身，只将修改结果带回主对话 |
| 后台整理资料 | 在后台启动任务，分阶段汇报进度，等待期间释放工作线程 |
| 人工审核 | 分身提出问题后暂停，应用核对回复人和请求 ID，再恢复任务 |

框架随应用一起编译和运行。仓库提供命令行示例，HTTP 接口、网页和登录认证由接入方提供。

## 示例 · 两个分身协作修改一条通知

假设你要发布一条读书会通知。原稿是「读书会将会在周五举行。」你希望校对分身精简措辞，最终由自己决定是否采用。

在项目根目录执行以下命令。需要 Go 1.23 或更高版本，首次构建需获取 YAML 解析依赖。

```sh
go run ./examples/human-approval
```

程序显示校对稿后，输入 `y` 并回车。终端会显示以下内容。

```text
校对稿为「读书会将在周五举行。」。是否通过？[y/N]
y
已通过，定稿为「读书会将在周五举行。」
```

再次运行并输入 `n`，终端会提示未通过。示例只在终端展示决定，不会保存或发布文稿。

[示例代码](examples/human-approval/main.go) 通过 `Agent.Start` 启动后台任务。写作分身用 `exec_skill` 加载 [revise 技能](examples/human-approval/revise/SKILL.md)，在独立上下文中用 `agent_chat` 请求校对，再通过 `receipt` 等待你的决定。应用调用 `Respond` 恢复任务。示例用本地函数模拟模型，只做固定的文字替换，无需 API 密钥。

## 所有示例

| 命令 | 可以看到的行为 |
| --- | --- |
| `go run ./examples/adaptive-review` | 从直接交稿切换到同伴校对 |
| `go run ./examples/feedback` | 人工反馈、跨进程保留评分，可选接入真实模型 |
| `go run ./examples/self-play` | 对比冻结基线、模拟训练和冻结复测 |
| `go run ./examples/hello-agent` | 最小对话，可选接入真实模型 |
| `go run ./examples/multi-agent` | 两个显式互相授权的分身交换消息 |
| `go run ./examples/background-task` | 汇报进度、延迟恢复、查看事件顺序 |
| `go run ./examples/human-approval` | 技能隔离、同伴校对、人工确认和恢复 |

## 接入模型

hello-agent 和 feedback 示例读取下列环境变量。将地址改成可信的 Chat Completions 接口根路径。需要鉴权时，由宿主安全注入 `LLM_API_KEY`。其他示例固定使用本地函数。

```sh
LLM_BASE_URL=http://127.0.0.1:11434/v1 LLM_MODEL=your-model go run ./examples/hello-agent
```

支持非流式文本和函数调用。实际模型需要支持所用的工具协议。也可直接实现 `model.Model`。

## 嵌入已有项目

当前模块路径为 `github.com/linzechengzach/agent-framework`。在相邻的 Go 项目中，可用本地替换进行开发。

```sh
go mod edit -require=github.com/linzechengzach/agent-framework@v0.0.0
go mod edit -replace=github.com/linzechengzach/agent-framework=../agent-framework
```

将以下代码保存为示例应用的 `main.go`，执行 `go mod tidy`。运行前导出 `LLM_BASE_URL` 和 `LLM_MODEL`，然后执行 `go run .`。需要鉴权时再提供 `LLM_API_KEY`。

```go
package main

import (
    "context"
    "fmt"
    "log"
    "os"
    "github.com/linzechengzach/agent-framework/agent"
    "github.com/linzechengzach/agent-framework/identity"
    "github.com/linzechengzach/agent-framework/memory"
    "github.com/linzechengzach/agent-framework/model"
    "github.com/linzechengzach/agent-framework/prompt"
)

func main() {
    a := agent.Agent{
        Identity: identity.Agent{OwnerID:"team", AgentID:"helper", Role:"editor"},
        Model: model.OpenAI{BaseURL:os.Getenv("LLM_BASE_URL"),
            Model:os.Getenv("LLM_MODEL"), APIKey:os.Getenv("LLM_API_KEY")},
        Prompt: prompt.Template("You are an {{.Agent.Role}}. {{.Note}}"),
        Memory: memory.New(),
    }
    reply, err := a.Chat(context.Background(), "session-1", "把这句话改得简洁：会议将会在周五举行。")
    if err != nil { log.Fatal(err) }
    fmt.Println(reply)
}
```

## 能力授权

默认没有任何工具、技能或同伴权限。在 `config.Policy` 中声明初始工具 `Tools`、允许加载的技能 `Skills`、仅经技能授权的额外工具 `SkillTools` 和同伴 `Peers`。自定义工具需先通过 `tool.Registry.Register` 注册，再授予使用权。内置名称保留。宿主须在工具中校验输入与对象权限。

| 内置工具 | 参数 | 行为 |
| --- | --- | --- |
| spawn | text | 从前台启动一个独立后台任务，返回任务 ID |
| yield | milliseconds | 暂停 1 至 86400000 毫秒，再从该调用恢复 |
| report | text | 写入进度事件 |
| receipt | text | 请求任务所有者输入，等待单次有效回复 |
| agent_chat | to, text | 向同一所有者下的授权同伴发消息 |
| load_skill | name | 在本轮加载指令并开启允许的技能工具 |
| exec_skill | name, input | 在隔离的消息列表中执行技能，只返回结果 |

`report`、`yield`、`receipt` 仅在后台主循环可用。暂停调用须单独发出。隔离技能同步执行，禁止递归执行子技能。默认每次循环最多 24 轮。运行时不预装命令执行和任意文件读取工具。

## 运行边界

- 单进程调度。可通过 `memory.Open(dir)` 持久化消息和显式设置的长期笔记。任务、计时器、审批和事件仅驻留内存，重启后不会恢复。任务事件和历史暂未自动淘汰。
- 宿主负责认证和权限映射。ID 取自可信会话。不要直接把外部请求中的身份传给框架。使用可信技能目录，避免链接到目录外的资源。文件记忆使用明文 JSON。
- `receipt` 收集输入。需要强制审批的操作必须在宿主工具内验证授权。模型回复不能充当授权凭据。
- 关闭任务引擎前确保模型与工具遵守上下文取消。并发调用同一会话时，应用按需串行化输入。初始化后将分身配置视为只读。

详见 [架构与扩展](docs/architecture.md)、[贡献说明](CONTRIBUTING.md) 和 [发布前检查](docs/release.md)。

## Project vision

Agent Framework aims to let a primary agent coordinate a distributed pool of assistants. The current Go runtime supports single-process collaboration and feedback-driven strategy selection.
