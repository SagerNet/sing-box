# MASQUE 客户端

!!! question "自 sing-box 1.15.0 起"

`masque-client` endpoint 是一个基于 HTTP 的 IP 代理（[RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484)，CONNECT-IP）客户端。

## 结构

```json
{
  "type": "masque-client",
  "tag": "masque-client",

  "server": "127.0.0.1",
  "server_port": 443,
  "username": "",
  "password": "",
  "protocol": "connect-ip",
  "path": "",
  "headers": {},
  "version": 0,
  "disable_version_fallback": false,
  "http2_connect_mode": "extended",
  "capsule_include_context_id": true,
  "tls": {},
  "address": [],
  "advertise_routes": [],
  "system": false,
  "name": "",
  "mtu": 1280,
  "on_demand": false,

  ... // HTTP2 字段 / QUIC 字段
  ... // UDP NAT 字段
  ... // 拨号字段
}
```

!!! note ""

    当内容只有一项时，可以忽略 JSON 数组 [] 标签

## 字段

### server

==必填==

服务器地址。

### server_port

==必填==

服务器端口。

### username

Basic 认证用户名。

### password

Basic 认证密码。

### protocol

HTTP/1.1 的 `Upgrade` 标头或 HTTP/2、HTTP/3 扩展 CONNECT 请求的 `:protocol` 伪标头中使用的协议标识。

默认使用 `connect-ip`。

### path

IP 代理资源的 URI 模板路径，可以包含 `target` 和 `ipproto` 变量。

默认使用 `/.well-known/masque/ip/{target}/{ipproto}/`。

### headers

HTTP 请求的额外标头。

### version

HTTP 版本。

可用值：`1`、`2`、`3`。

默认使用 `3`。

当为 `2` 时，[QUIC 字段](#quic-字段) 替换为 [HTTP2 字段](#http2-字段)。

### disable_version_fallback

禁用自动回退到更低的 HTTP 版本。

### http2_connect_mode

选择 HTTP/2 的 CONNECT 请求格式，从 HTTP/3 回退到 HTTP/2 时也生效。

- `extended`（默认）使用扩展 CONNECT，包含 [protocol](#protocol) 和 [path](#path)。
- `plain` 向指定主机和端口发送普通 CONNECT 请求，省略 `:protocol`、`:scheme` 和 `:path`，也不会自动添加 `Capsule-Protocol` 标头。
  可通过 [headers](#headers) 设置服务器要求的额外标头。

### capsule_include_context_id

在 DATAGRAM 胶囊内的 IP 包前包含值为 0 的上下文 ID。默认启用。

如果服务器在 DATAGRAM 胶囊内直接收发原始 IP 包，请禁用此选项。
HTTP/3 原生数据报始终包含上下文 ID。

### tls

TLS 配置，参阅 [TLS](/zh/configuration/shared/tls/#出站)。

HTTP/3 需要 TLS。

### address

以 CIDR 格式指定的本地静态隧道地址，例如 `192.0.2.2/32` 和 `2001:db8::2/128`。

留空时，客户端向服务器请求分配地址。
配置后，客户端在每次连接时使用这些地址，并忽略服务器下发的地址。
客户端接收目标地址属于这些前缀或 [advertise_routes](#advertise_routes) 中所列前缀的数据包。

### advertise_routes

向服务器声明的 IP 前缀列表。

服务器会把发往这些前缀的流量路由到此 endpoint，并在此作为入站流量处理。

### system

使用系统接口。

需要特权且不能与已有系统接口冲突。

如果禁用，sing-box 将使用内部网络栈。

### name

系统接口的自定义接口名称。

默认使用自动生成的 `masque` 接口名称。

### mtu

隧道 MTU。

默认使用 `1280`。

### on_demand

允许该 endpoint 在需要时断开连接。

## HTTP2 字段

当 `version` 为 `2` 时。

参阅 [HTTP2 字段](/zh/configuration/shared/http2/)。

## QUIC 字段

当 `version` 为 `3`（默认）时。

参阅 [QUIC 字段](/zh/configuration/shared/quic/)。

## UDP NAT 字段

参阅 [UDP NAT 字段](/zh/configuration/shared/udp-nat/)。

## 拨号字段

参阅 [拨号字段](/zh/configuration/shared/dial/)。
