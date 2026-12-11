# SimOne CLI

通过命令行查询和操作 SimOne 的用例、资源、测试任务、评测和系统。以下示例使用 `simone`；在 Windows PowerShell 中，如果程序只在当前目录，请用 `.\simone.exe`。

## 快速开始

从源码构建（需要 Go 1.26.0 或更新版本）：在仓库根目录运行 `go build -o simone.exe .`。已有可执行文件时可跳过这一步。

```text
simone config init
simone auth status
simone schema
simone schema asset map list
simone asset map list
```

`config init` 引导选择服务地址、保存配置并登录。已在所选服务登录且会话仍有效时，不会重复打开浏览器。已有配置但需要重新登录时，用 `simone auth login`。

## CLI 用法总表

| 想做什么 | 命令示例 |
| --- | --- |
| 查看当前版本的命令 | `simone --help` |
| 初始化配置 | `simone config init` |
| 登录、检查状态、退出 | `simone auth login` / `simone auth status` / `simone auth logout` |
| 看 API 分类与数量 | `simone schema` |
| 看某个业务组或子组 | `simone schema asset` / `simone schema asset map` |
| 看单条接口的输入与输出 | `simone schema asset map list` |
| 看命令的实际 flag | `simone asset map list --help` |
| 执行第一条查询 | `simone asset map list` |
| 查看 shell 补全用法 | `simone completion --help` |

`schema` 的无参数总览不包含所有命令组；完整命令树以 `--help` 为准。初始化请用 `config init`，不要用根级占位命令 `init`。

## 给 Agent

SimOne 提供两个 Skill：

| Skill | 用途 |
| --- | --- |
| [simone-setup](skills/simone-setup/SKILL.md) | 检查或准备 CLI、配置服务、完成浏览器授权和只读验证 |
| [simone-cli](skills/simone-cli/SKILL.md) | 查找命令、核对参数、执行操作并判断结果 |

在本仓库根目录运行 `npx skills add .`，选择这两个 Skill。

安装 Skills **不会安装 `simone` 或完成登录**。如果 Agent 环境还不能执行 `simone`，先按 `simone-setup` 操作。业务分类由 CLI 提供，不需要另外安装分类 Skill。
