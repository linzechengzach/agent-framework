# 发布前检查

尚未选定许可证，也未授予公众再分发权限。

1. 核实权属、对外发布授权、第三方模块的许可证和署名要求。由权利人选择许可证后加入 LICENSE。
2. 确认 go.mod、Go 导入路径和 README 均使用 `github.com/linzechengzach/agent-framework`。
3. 检查最终源码包、发布历史和构建产物，排除未授权资料、日志、凭据和本机配置。
4. 在干净目录执行 go mod verify、go vet ./... 和 go test -race ./...，运行七个示例。确认真实模型的工具调用兼容性后再说明支持范围。
