# SimOne CLI

通过命令行查询和操作 SimOne 的用例、资源、测试任务、评测和系统。以下示例使用 `simone-cli`；在 Windows PowerShell 中，如果程序只在当前目录，请用 `.\simone-cli.exe`。

## 快速开始

从源码构建（需要 Go 1.26.0 或更新版本）：在仓库根目录运行 `go build -o simone-cli.exe .`。已有可执行文件时可跳过这一步。

```text
simone-cli config init
simone-cli auth status
simone-cli schema
simone-cli schema asset map list
simone-cli asset map list
```

`config init` 引导选择服务地址、保存配置并登录。已在所选服务登录且会话仍有效时，不会重复打开浏览器。已有配置但需要重新登录时，用 `simone-cli auth login`。

## CLI 用法总表

| 想做什么 | 命令示例 |
| --- | --- |
| 查看当前版本的命令 | `simone-cli --help` |
| 初始化配置 | `simone-cli config init` |
| 登录、检查状态、退出 | `simone-cli auth login` / `simone-cli auth status` / `simone-cli auth logout` |
| 看 API 分类与数量 | `simone-cli schema` |
| 看某个业务组或子组 | `simone-cli schema asset` / `simone-cli schema asset map` |
| 看单条接口的输入与输出 | `simone-cli schema asset map list` |
| 看命令的实际 flag | `simone-cli asset map list --help` |
| 执行第一条查询 | `simone-cli asset map list` |
| 查看 shell 补全用法 | `simone-cli completion --help` |

## 业务与 Skill 索引

| 命令组 | 能力 | Skill |
| --- | --- | --- |
| `algorithm` | 仿真算法镜像和脚本检查 | [算法](skills/simone-algorithm/SKILL.md) |
| `asset` | 地图、场景、模型、主车资源和同步 | [资源](skills/simone-asset/SKILL.md) |
| `asset-instance` † | 主车资产实例 | [资产实例](skills/simone-asset-instance/SKILL.md) |
| `auth` | 登录、会话状态和退出 | [认证](skills/simone-auth/SKILL.md) |
| `case` | 用例、目录、数据和版本 | [用例](skills/simone-case/SKILL.md) |
| `config` | 服务器配置及初始化 | [配置](skills/simone-config/SKILL.md) |
| `evaluation` | 评测预设、算子、镜像和用例集 | [评测](skills/simone-evaluation/SKILL.md) |
| `hil` | V2X-HIL 设备状态及启停 | [HIL](skills/simone-hil/SKILL.md) |
| `juicefs` † | 文件系统预热 | [JuiceFS](skills/simone-juicefs/SKILL.md) |
| `schema` | API 分类、必填参数和响应结构 | [命令发现](skills/simone-schema/SKILL.md) |
| `server-config` | 服务端与部署配置 | [服务端配置](skills/simone-server-config/SKILL.md) |
| `sog-cache` † | 静态场景缓存准备 | [SOG 缓存](skills/simone-sog-cache/SKILL.md) |
| `system` | 健康检查、环境预设、Agent 和 Worker | [系统](skills/simone-system/SKILL.md) |
| `test` | 测试计划、任务及运行会话 | [测试](skills/simone-test/SKILL.md) |
| `worker-binding` † | 资产与执行 Worker 的绑定 | [Worker 绑定](skills/simone-worker-binding/SKILL.md) |

† 这些组不计入无参数 `schema` 的总览，但仍可通过 `--help` 和 `schema <组名>` 直接查看。`help`、`completion` 由 Cobra 提供；根级 `init` 是占位命令，不用于初始化，请用 `config init`。

## 给 Agent

从 [共享规则](skills/simone-shared/SKILL.md) 开始，再按上表选择业务 Skill。文档给入口和业务判断；命令是否存在、必填项和返回结构以运行中的 CLI 为准。业务输出由各上游决定，不要假设所有接口共用同一个 JSON 外层。
