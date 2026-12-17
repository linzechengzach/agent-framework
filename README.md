# Agent Framework

Agent Framework 是一个可嵌入 Go 应用的多分身运行库。它适合把需要多步协作、等待或人工确认的工作交给 AI 分身执行。应用负责定义分身的职责和权限，框架负责调用模型、传递消息、保存会话和调度任务。

[部署指南](docs/deployment.md) · [架构与扩展](docs/architecture.md) · [示例源码](examples/)

## Project vision

> The Agent Clone Frame is a distributed agent cloning framework that supports creating clones at the thread level, enabling the main agent to manage and schedule a large pool of sub-agents.

The current release runs in a single Go process. Distributed scheduling is a project goal.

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

## 其他运行方式

| 命令 | 可以看到的行为 |
| --- | --- |
| `go run ./examples/hello-agent` | 最小对话，可选接入真实模型 |
| `go run ./examples/multi-agent` | 两个显式互相授权的分身交换消息 |
| `go run ./examples/background-task` | 汇报进度、延迟恢复、查看事件顺序 |
| `go run ./examples/human-approval` | 技能隔离、同伴校对、人工确认和恢复 |

## 接入模型

仅 hello-agent 示例读取下列环境变量。将地址改成可信的 Chat Completions 接口根路径。需要鉴权时，由宿主安全注入 `LLM_API_KEY`。其他示例固定使用本地函数。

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
