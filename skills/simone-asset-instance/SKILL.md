---
name: simone-asset-instance
description: "查找和创建 SimOne 主车资产实例；区别于资源库的可复用模板。"
metadata:
  requires:
    bins: ["simone-cli"]
---

# 主车资产实例

先读 [共享规则](../simone-shared/SKILL.md)。

用 `simone-cli schema asset-instance` 查看 `list` 和 `create`。查具体主车已有的实例选 `list`；查可复用模型、传感器和动力学资源选 `asset`。实例创建是写操作。这组不在无参数 `schema` 里，但可直接查询。
