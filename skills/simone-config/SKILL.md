---
name: simone-config
description: "使用 SimOne CLI 初始化配置、选择本地或云端服务以及查看本机配置。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 配置

先读 [共享规则](../simone-shared/SKILL.md)。

- `simone-cli config init`：选择本地、云端或自定义地址，将所选地址保存为 `serverUrl`，再检查登录；需要时走浏览器授权。
- `simone-cli config show`：原样展示当前配置内容，可能包含 token 和设备凭据。不要在 Agent 会话、共享终端或日志里运行或转发输出；只需确认登录时用 `simone-cli auth status`。

Windows 配置位置为 `%USERPROFILE%\.simone-cli\config.json`。切换服务地址会清理旧服务的登录凭据。不要用根级 `simone-cli init`：它不是配置向导。
