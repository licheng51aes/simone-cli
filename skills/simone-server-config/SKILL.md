---
name: simone-server-config
description: "读取 SimOne 服务端配置摘要和部署配置，区别于本机 CLI 配置。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 服务端配置

先读 [共享规则](../simone-shared/SKILL.md)。

`simone-cli server-config get` 查看服务端配置摘要；`server-config deploy-config` 读取部署配置。只报告用户需要的字段，不转发整份部署配置。若要设置本机 CLI 的目标地址，用 `config init`，不要把它与服务端部署配置混淆。
