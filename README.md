# SimOne CLI

通过命令行查询和操作 SimOne 的用例、资源、测试任务、评测和系统。以下示例使用 `simone`；在 Windows PowerShell 中，如果程序未加入 PATH，请用 `.\build\win32-x64\simone.exe`。

## 快速开始

从源码构建需要 Go 1.26.0 或更新版本和 Node.js。在仓库根目录运行 `npm run build`，可执行文件生成在 `build` 的平台目录下；运行 `npm run pack` 会在 `build` 目录生成 npm 包。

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
| 查看 CLI 的 npm 包版本 | `simone version` |
| 查看支持的命令 | `simone --help` |
| 初始化配置 | `simone config init` |
| 登录、检查状态、退出 | `simone auth login` / `simone auth status` / `simone auth logout` |
| 看 API 分类与数量 | `simone schema` |
| 看某个业务组或子组 | `simone schema asset` / `simone schema asset map` |
| 看单条接口的输入与输出 | `simone schema asset map list` |
| 列出 UI 动作及用途 | `simone schema ui`（看 `inputSchema.properties.action.oneOf`） |
| 看指定 UI 动作的参数 | `simone schema ui pageTestPlan` |
| 看命令的实际 flag | `simone asset map list --help` |
| 执行第一条查询 | `simone asset map list` |
| 在当前环境的在线网页打开测试计划 | `simone ui --action pageTestPlan` |
| 查看 shell 补全用法 | `simone completion --help` |

`schema` 的无参数总览不包含所有命令组；完整命令树以 `--help` 为准。初始化请用 `config init`，不要用根级占位命令 `init`。

`simone ui --action pageTestPlan --params '{}'` 只向 CLI 当前连接的 TaskServer 下、同一账号的在线网页发送导航请求。`--action` 必填，`--params` 必须是 JSON 对象，省略时按 `{}` 处理。

`simone schema ui <action>` 离线显示指定动作的参数定义，以 CLI 内置的 Schema 清单为准。动作和执行逻辑由 Web 前端的 `WebPages/src/services/ws/uiActionRegistry.ts` 定义；清单只包含动作名、说明和显式参数定义。维护时在 `simone-web` 根目录运行以下命令重新生成清单，再构建 CLI（加 `--check` 可检查清单是否过期）：

```powershell
node Scripts/export-ui-action-schema.js ..\simone-cli\cmd\schema\uiActionSchema.json
```

返回的 `data` 包含 `delivered`、`succeeded`、`failed` 和 `unconfirmed`；`no-online-page` 表示没有可接收指令的页面。

## 给 Agent

SimOne 提供一个 [simone-cli Skill](skills/simone-cli/SKILL.md)，涵盖 CLI 的安装、配置、命令发现和使用。

安装 npm 包后可用以下命令管理 SimOne Skills：

| 命令 | 用途 |
| --- | --- |
| `simone skills install --global` | 安装到用户目录；省略作用域时仍默认全局安装 |
| `simone skills install --local` | 安装到当前项目；请在目标项目目录运行 |
| `simone skills show` | 查看本 CLI 已安装的 Agent、Skill、作用域和路径 |
| `simone skills uninstall` | 卸载全局及清单记录的所有项目级安装；`remove` 仍可用 |

安装时可在交互终端选择 Agent，或通过可重复的 `--agent` 指定。安装信息记录在用户目录下的 `.simone-cli\skills-manifest.json`；卸载只移除未被修改的受管 Skill，不清理手动安装的文件。

安装 Skill **不会安装 `simone` 或完成登录**。如果 Agent 环境还不能执行 `simone`，按 Skill 中的准备步骤操作。业务分类由 CLI 提供，不需要另外安装分类 Skill。
