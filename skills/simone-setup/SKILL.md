---
name: simone-setup
description: 安装或检查 SimOne CLI，首次选择服务环境、完成浏览器登录并验证只读访问。用于找不到 simone、尚未配置或会话失效时。
---

# 准备 SimOne CLI

1. **检查 CLI。** 在 Agent 实际执行命令的环境里运行 `simone --help`。如果找不到命令，让用户使用可信来源提供的可执行文件，或从 SimOne CLI 源码根目录用 Go 1.26.0 或更新版本构建：Windows 用 `go build -o simone.exe .`，其他系统用 `go build -o simone .`。将可执行文件所在目录加入该环境的 `PATH`，或使用明确的可执行文件路径（如 PowerShell 的 `.\simone.exe`）。重新运行 `--help` 确认可用。安装 Skill 不会安装 CLI。
2. **复用现有登录。** 执行 `simone auth status`。已有可用会话且服务环境符合用户意图时，不重新初始化或登录。不要用 `simone config show` 检查状态：它可能输出凭据。网络或网关错误不是会话失效，不要据此重置配置。
3. **需要交互时交给用户。** 首次配置让用户在自己的交互终端运行 `simone config init`，选择本地、云端或自定义地址，并在浏览器确认授权。已有配置但未登录或会话失效时，用 `simone auth login`。切换服务前先确认目标，切换会清除旧服务的登录凭据。不要在用户看不到授权提示的 Agent 调用里阻塞等待，也不要索要 token、设备码或完整配置。
4. **回到 Agent 环境验证。** 用户完成后重新运行 `simone auth status`，并挑一条与用户任务相关的只读命令验证，例如 `simone asset map list`。先用 `--help` 和 `schema` 核对实际参数。认证通过不等于目标服务已授权；如果未做业务请求或请求失败，分别报告认证和业务结果。
