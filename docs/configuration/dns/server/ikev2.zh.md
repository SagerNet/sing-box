---
icon: material/new-box
---

!!! question "自 sing-box 1.15.0 起"

# IKEv2

### 结构

```json
{
  "dns": {
    "servers": [
      {
        "type": "ikev2",
        "tag": "",

        "endpoint": "ikev2-client",
        "accept_default_resolvers": false,
        "accept_search_domain": false
      }
    ]
  }
}
```

### 字段

#### endpoint

==必填==

[IKEv2 客户端端点](/zh/configuration/endpoint/ikev2-client) 的标签。

每个客户端端点只能关联一个 IKEv2 DNS 服务器。

DNS 查询会通过该端点发送到 IKEv2 服务器推送的 DNS 服务器。推送的分流 DNS 域名（[RFC 8598](https://datatracker.ietf.org/doc/html/rfc8598)）下的查询始终使用这些服务器。

推送的 DNS 设置不会安装到操作系统中。

#### accept_default_resolvers

未推送分流 DNS 域名时，将推送的 DNS 服务器用作默认解析器。

否则，推送的分流 DNS 域名之外的查询返回 `NXDOMAIN`。

#### accept_search_domain

启用时，推送的分流 DNS 域名同时用作搜索域：单标签查询（例如 `intranet`）会依次附加各个域名重试，直到其中一个解析成功。

如果所有扩展均返回 `NXDOMAIN`，原始单标签查询按普通默认解析器行为处理。

### 示例

```json
{
  "dns": {
    "servers": [
      {
        "type": "local",
        "tag": "local"
      },
      {
        "type": "ikev2",
        "tag": "ikev2-dns",
        "endpoint": "ikev2-client"
      }
    ],
    "rules": [
      {
        "preferred_by": "ikev2-dns",
        "action": "route",
        "server": "ikev2-dns"
      }
    ],
    "final": "local"
  }
}
```
