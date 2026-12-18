# `simone ui vehicleedit`：主车编辑器

用 `simone ui vehicleedit --help` 发现子命令，再用子命令的 `--help` 核对参数。每个子命令都传 `--vehicle-id <ID> --format json`；同一个主车 ID 可能匹配多个在线页面。

主车 ID 未知时，先用 `simone asset vehicle list --search "主车名称"`，在 `data.vehicles` 中按 `name` 匹配并使用该项的 `id`。不要把车型 ID `classId` 用作 `--vehicle-id`。

运行 `simone ui vehicleedit open --vehicle-id <ID> --format json` 会在 CLI 所在机器的默认浏览器新开编辑页，不需要从主车管理进入，也不会切换已有标签页。`editor_opening` 仅表示已发出打开请求，`data.url` 是编辑页地址。用 `get-state` 确认页面就绪，不要重复执行 `open`，否则会打开多个编辑同一主车的标签页。浏览器需登录与 CLI 相同的账号。若返回 `ui/browser_open_failed`，报告未能打开，并给出错误中可手动打开的地址。

| 子命令 | 操作与参数 |
| --- | --- |
| `open` | 打开指定主车的编辑器 |
| `get-state` | 只读当前草稿和页面已加载的候选资源；`--offset` 续读 |
| `get-camera` | 读取实时视口镜头，不是车载摄像头传感器 |
| `capture-viewport` | 截取主 3D 画布一帧，下载为 PNG，返回本地文件路径 |
| `set-camera` | 用 `--view` 切换预设；透视支持 `--alpha-deg`、`--beta-deg`、`--radius`，正交支持 `--ortho-height` |
| `set-sensor` | `--preset-id` 指预设；无同类则新增，有一个则替换，多个用 `--sensor-id` 指定 |
| `replace-dynamics` | `--preset-id` 指兼容且无需外部配置的预设，只改草稿 |
| `rename` | `--name` 指新名称，只改名，不保存其他草稿修改 |
| `save` | 原地保存草稿；不自动覆盖冲突或另存 |
| `exit` | 无未保存改动时直接退出；明确获准丢弃改动后才传 `--discard` |

## 先读状态，再设置草稿

1. 在编辑器就绪后运行 `simone ui vehicleedit get-state --vehicle-id <ID> --format json`。`data.results` 中每个条目对应一个页面；`installed` 是当前草稿（模型、传感器实例 ID、已有 `presetId`、动力学），`available` 是该页已加载的可选模型和预设摘要，不是已装资源，也不保证兼容。`readOnly: true` 时只能读取，不能替换。`asset … list` 查的是服务端资源库，不能代替这个状态。
2. 资源条目分批返回。用每个结果的 `pagination.counts` 看各组总数；`nextOffset < total` 时传 `--offset <nextOffset>` 续读。如果同一主车有多个编辑页，续读或修改前让用户只保留目标编辑页，不要合并多个页的状态。
3. 从 `available.sensorPresets` 选预设，运行 `simone ui vehicleedit set-sensor --vehicle-id <ID> --preset-id <预设ID> --format json`。没有同 `classId`、同 `category` 的实例时按网页规则新增，只有一个则原地替换。若返回 `sensor_instance_required`，从 `installed.sensors` 确认目标后传 `--sensor-id`；指定不存在或不兼容的实例不会新增。页面结果的 `operation` 为 `added` 或 `replaced`，`sensorId` 是实际实例 ID。替换保留实例名、位姿及输出绑定。不支持设置视角或目标级融合传感器，也不支持删除传感器或换主车模型。
4. 动力学从 `available.dynamicsPresets` 选择，对照 `installed.model.supportedDynamicsTypes`（如有）；编辑器仍会校验兼容性，不支持外部接入或需本地工具配置的模板。传感器新增如果需要网页确认，会返回 `selection_required`，不表示新增完成。
5. 操作完成后重新从头读 `get-state`，核对传感器的 `presetId` 或 `installed.dynamics.id`。只有用户要求持久化时才执行 `save`。

`simone ui vehicleedit capture-viewport --vehicle-id <ID> --format json` 用当前视角截取主 3D 画布，不截列表、面板或整个浏览器。用能读取本地图片的工具打开 `data.results[0].path`；单张 PNG 保存在 CLI 机器的临时目录，不是网页机器的路径。若返回 `ui/multiple_viewport_pages`，让用户只保留目标编辑页再重试，不自动选择页面。`get-camera` 另读镜头参数。

`rename`、`save`、`exit` 只对唯一匹配的编辑页执行，不需要用户点击网页确认。只在 `data.type` 分别为 `renamed`、`saved`、`exited` 时报告完成；`data.results[0].changed: false` 表示无需写入。遇到 `ui/no_editor_target`，打开对应主车；遇到 `ui/multiple_editor_pages`，让用户只保留目标页；遇到 `ui/editor_target_unconfirmed`，先检查已打开页面和版本，不擅自重试。

`data.type: selection_required` 表示没有执行操作；按 `data.selection.reason` 和 `options` 处理，不把 `ok: true` 当作操作成功。退出遇到 `unsaved_changes`，在对话里询问用户：选择保存时先运行 `save`，确认 `saved` 后再运行 `exit`；明确选择丢弃时才运行 `exit --discard`。重名时询问新名称；有保存冲突或要求另存时说明阻塞，不自动覆盖或另存。旧 `replace-sensor` 只为兼容保留，仍要求已装实例 ID。

遇到 `ui/no_online_page` 或 `ui/action_not_handled` 时，核对环境、目标页面、主车和参数。遇到 `ui/action_unconfirmed`、`ui/action_in_progress` 或写入时网络中断，不要自动重试，先核对网页实际状态。`api/invalid_ui_response` 时检查 Web 与服务端版本，不把不完整回执当成功。
