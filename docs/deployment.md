# Agent Framework 部署指南

Agent Framework 是 Go 库，部署单元是使用它的可执行程序。想先看效果，可以运行自带的命令行示例。要接入自己的产品，就把框架编译进自己的 Go 应用。框架本身不监听端口，也不要求部署数据库或消息队列。

下文命令适用于 macOS 和 Linux 的 Bash 或 Zsh。除特别说明外，从解压后的 `agent-framework/` 根目录执行，目录内应有 `go.mod` 和 `examples/`。

## 1. 准备构建环境

构建机需要 Go 1.23 或更高版本。首次获取依赖时，需要可用的 Go 模块代理或已填充的模块缓存。目标机只运行编译好的示例时无需安装 Go。

```sh
go version
go mod download
go mod verify
go test ./...
```

校验成功会显示 `all modules verified`。测试通过后，带测试的包显示 `ok`，其他包可能显示 `[no test files]`。默认测试使用本地函数或模拟 HTTP 响应，不会请求真实模型。

## 2. 在本机验证运行环境

```sh
mkdir -p bin
go build -trimpath -o bin/human-approval ./examples/human-approval
printf 'y\n' | ./bin/human-approval
printf 'n\n' | ./bin/human-approval
```

两次运行的最后一行应分别为 `已通过，定稿为「读书会将在周五举行。」` 和 `未通过，保留草稿。`。这同时验证了后台任务、技能加载、分身通信和人工回复。手动体验时直接执行 `./bin/human-approval`，在五分钟内输入决定。每次运行只处理一条内置草稿，打印结果后退出。

若目标环境没有交互式终端，可以用以下命令验证任务调度。预期输出中包含 `waiting`、`completed`，最后一行为 `摘要已完成`。

```sh
go run ./examples/background-task
```

## 3. 生成 Linux 可执行文件

在目标机执行 `uname -m` 确认 CPU 架构。`x86_64` 对应 Go 的 `amd64`，`aarch64` 或 `arm64` 对应 `arm64`。下例在构建机上为 Linux x86-64 生成二进制。

```sh
mkdir -p bin
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath \
  -o bin/human-approval-linux-amd64 ./examples/human-approval
go version -m bin/human-approval-linux-amd64
```

检查输出中的 `GOOS=linux` 和 `GOARCH=amd64`。如果目标机是 ARM64，将命令及文件名中的 `amd64` 一并替换为 `arm64`。

通过现有发布渠道将该文件复制到目标机。示例已用 `go:embed` 嵌入技能文件，无需额外复制源码或技能目录。在目标机的文件所在目录执行以下命令。

```sh
chmod 755 ./human-approval-linux-amd64
printf 'y\n' | ./human-approval-linux-amd64
```

确认最后一行与本机通过分支一致。若目标平台与构建机不同，只在目标平台执行对应的二进制文件。

## 4. 可选接入真实模型

先用 `hello-agent` 验证连接。交互式评分示例 `feedback` 也读取模型环境变量。未设置 `LLM_BASE_URL` 时，它会在本地回显输入。看到 `收到「你好」` 只能证明本地示例可以运行。

| 变量 | 使用方式 |
| --- | --- |
| `LLM_BASE_URL` | 填模型服务的 API 根路径，例如 `http://127.0.0.1:11434/v1`。适配器会追加 `/chat/completions` |
| `LLM_MODEL` | 启用真实模型时必填，使用服务实际提供的模型标识 |
| `LLM_API_KEY` | 按需通过部署环境的密钥管理功能注入，适配器以 Bearer 方式发出 |

以下命令假设同一台机器上已有兼容服务。请将 `your-model` 替换为实际模型名。远程接口应使用可信的 HTTPS 地址，避免将密钥写入源码、镜像或脚本。

```sh
export LLM_BASE_URL=http://127.0.0.1:11434/v1
export LLM_MODEL=your-model
go run ./examples/hello-agent
```

用服务端请求日志确认收到一次 `POST /v1/chat/completions`，并检查终端返回的模型回复。这个步骤仅验证文本对话。分身需要调用工具时，还应在自己的应用中验证模型对 `tools` 和 `tool_calls` 的支持。`go run ./examples/feedback` 在模型模式下每轮先请求一次 JSON 状态估计，再请求回答。其余示例固定使用本地函数。

### 保存学习记录

```sh
mkdir -p bin
go build -trimpath -o bin/feedback ./examples/feedback
AGENT_FEEDBACK_PATH=./data/feedback.json ./bin/feedback
```

如果仅想体验离线评分，启动前执行 `unset LLM_BASE_URL LLM_MODEL LLM_API_KEY`。每个反馈文件只由一个进程管理，文件所在目录需可写。容器重启后需要保留学习结果时，挂载整个数据目录。示例使用固定本地身份，多用户应用必须从可信会话中获取身份。详情见[自适应分身指南](adaptive.md)。

## 5. 将框架部署到自己的 Go 应用

假设应用和框架位于同一父目录，结构如下。

```text
workspace/
├── agent-framework/
│   └── go.mod
└── my-app/
    ├── go.mod
    └── main.go
```

在已有的 `my-app/` 模块中执行以下命令。若是全新空目录，先执行 `go mod init example.org/my-app`，再将 [README 中的接入示例](../README.md#嵌入已有项目) 保存为 `main.go`。

```sh
go mod edit -require=github.com/linzechengzach/agent-framework@v0.0.0
go mod edit -replace=github.com/linzechengzach/agent-framework=../agent-framework
go mod tidy
go test ./...
mkdir -p bin
go build -trimpath -o bin/my-app .
```

使用 README 示例时，先配置第 4 节的模型环境变量，再执行 `./bin/my-app`。该示例发送一次改写请求后退出。实际应用的启动方式、监听地址和健康检查由你的入口程序决定。若已有服务入口，例如 `./cmd/server`，将构建命令末尾的 `.` 换成对应包路径。

本地 `replace` 只在构建时使用，CI 构建机也需要相同的目录布局。发布正式模块后，切换到实际模块路径和固定版本。运行时只部署宿主程序及它使用的外部资源。通过 `os.DirFS` 加载的技能需要随应用部署，并保证进程对目录有读权限。

## 6. 运行、升级与排查

- **数据保存**　`memory.New()` 只使用内存。要跨重启保存会话和笔记，可在宿主中调用 `memory.Open(dir)`，检查错误后将返回值赋给 `Agent.Memory`。为进程提供独占、可写、持久化的目录。JSON 文件为明文，限制访问并按需备份。
- **任务生命周期**　任务、审批请求、定时器和事件仅保存在进程内。多实例间不共享这些状态。同一任务的查询和回复应路由到创建它的实例。升级前停止接收新任务，等待已有任务结束或显式取消，再调用 `Engine.Close()`。关闭会取消尚未结束的任务。
- **权限**　由宿主从已认证会话确定所有者和审批人。只启用需要的工具、技能和同伴。真正写入外部系统的工具应自行检查授权与幂等性。
- **回滚**　保留上一版二进制和匹配的配置。新版本验证失败时切回上一版，重新检查对话和任务流程。回滚程序无法恢复已丢失的内存任务。

| 现象 | 检查方法 |
| --- | --- |
| 找不到 `go.mod` 或 `examples/` | 用 `pwd` 和 `go env GOMOD` 确认当前目录 |
| `replacement directory ... does not exist` | 检查应用的 `go.mod` 所在目录与框架目录的相对路径 |
| `exec format error` | 对照目标机 `uname -m` 与构建产物的 `go version -m` 输出 |
| `base URL and model required` | 检查模型地址和名称是否都已传给进程 |
| HTTP 401、403 或 404 | 检查密钥权限、模型名和接口地址，避免重复拼接 `/chat/completions` |
| 任务停在 `awaiting_input` | 检查审批人、当前请求 ID、任务 ID 和实例是否一致，确认请求没有超时或被使用 |

进一步了解 [架构与扩展](architecture.md) 或返回 [项目首页](../README.md)。
