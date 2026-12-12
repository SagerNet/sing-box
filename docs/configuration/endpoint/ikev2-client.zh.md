# IKEv2 客户端

!!! question "自 sing-box 1.15.0 起"

`ikev2-client` endpoint 是一个 IKEv2/IPsec（[RFC 7296](https://datatracker.ietf.org/doc/html/rfc7296)）客户端。

## 结构

```json
{
  "type": "ikev2-client",
  "tag": "ikev2-client",

  "server": "127.0.0.1",
  "server_port": 500,
  "transport": "udp",
  "nat_traversal_port": 4500,
  "tcp_fallback": true,
  "tcp_fallback_port": 4500,
  "local_id": "",
  "remote_id": "",
  "certificate": [],
  "certificate_path": "",
  "pre_shared_key": "",
  "username": "",
  "password": "",
  "client_certificate": [],
  "client_certificate_path": "",
  "client_key": [],
  "client_key_path": "",
  "eap_tls": {
    "identity": "",
    "server_name": "",
    "certificate": [],
    "certificate_path": "",
    "client_certificate": [],
    "client_certificate_path": "",
    "client_key": [],
    "client_key_path": ""
  },
  "ike_proposals": [],
  "esp_proposals": [],
  "post_quantum": "",
  "dpd_interval": "2m",
  "ike_lifetime": "4h",
  "child_lifetime": "2h",
  "system": false,
  "name": "",
  "mtu": 0,
  "on_demand": false,

  ... // UDP NAT 字段
  ... // 拨号字段
}
```

## 字段

### server

==必填==

服务器地址。

### server_port

所选传输方式的初始连接端口。`udp` 默认为 `500`，`udp_encapsulation` 和 `tcp` 默认为 `4500`。

### transport

| 值                  | 行为 |
|---------------------|------|
| `udp`               | 从 `server_port` 开始，然后切换到 `nat_traversal_port`（[RFC 3948](https://datatracker.ietf.org/doc/html/rfc3948)）。 |
| `udp_encapsulation` | 从第一条消息开始在 `server_port` 上使用 UDP 封装。 |
| `tcp`               | 在 `server_port` 上使用 TCP 封装（[RFC 9329](https://datatracker.ietf.org/doc/html/rfc9329)）。 |

默认使用 `udp`。

### nat_traversal_port

NAT 穿越使用的 UDP 端口。仅适用于 `udp`，默认为 `4500`。

如果与 `server_port` 相同，则从第一条消息开始使用 UDP 封装。

### tcp_fallback

建连期间 `udp` 或 `udp_encapsulation` 传输失败时，尝试通过 TCP 连接。

默认禁用。

### tcp_fallback_port

启用 `tcp_fallback` 时使用的 TCP 回退端口，默认为 `4500`。

### local_id

客户端的 IKE 身份。

| 格式                         | 身份类型                            |
|----------------------------|---------------------------------|
| IP 地址                      | `ID_IPV4_ADDR` / `ID_IPV6_ADDR` |
| 域名，或 `@` 加域名               | `ID_FQDN`                       |
| 电子邮件地址，或 `@@` 加值           | `ID_RFC822_ADDR`                |
| `@#` 加十六进制数字               | `ID_KEY_ID`                     |
| `dn:` 加可分辨名称              | `ID_DER_ASN1_DN`                |
| `%null`                    | `ID_NULL`                       |

可分辨名称按证书主题的顺序书写，与 `openssl x509 -subject` 的输出一致，例如 `dn:C=US, O=Example, CN=client`。

默认情况下，证书认证使用客户端证书中的身份，EAP-TLS 使用 EAP 身份，EAP-MSCHAPv2 使用 `username`，预共享密钥使用随机密钥 ID。

使用证书认证时，必须与证书匹配。

### remote_id

服务器的 IKE 身份，格式与 `local_id` 相同。

设置后，服务器必须使用此身份进行认证。

默认情况下，服务器证书必须对 `server` 有效。

### certificate

用于验证服务器证书的受信任 CA 证书行数组，PEM 格式。

如果为空，使用 [证书](/zh/configuration/certificate/) 中配置的受信任 CA 证书。

使用预共享密钥时不验证服务器证书。

### certificate_path

用于验证服务器证书的受信任 CA 证书路径，PEM 格式。

### pre_shared_key

使用预共享密钥认证。

服务器也使用同一密钥进行认证。

`pre_shared_key`、`username`、`client_certificate` 或 `client_certificate_path`、`eap_tls` 必须且只能设置其一。

### username

EAP-MSCHAPv2 用户名。

### password

EAP-MSCHAPv2 密码。

### client_certificate

用于 IKEv2 证书认证的客户端证书链行数组，PEM 格式。

### client_certificate_path

用于 IKEv2 证书认证的客户端证书链路径，PEM 格式。

### client_key

用于 IKEv2 证书认证的客户端私钥行数组，PEM 格式。

### client_key_path

用于 IKEv2 证书认证的客户端私钥路径，PEM 格式。

### eap_tls

使用 EAP-TLS 认证。

在 `eap_tls` 中，必须设置 `client_certificate` 或 `client_certificate_path` 其中之一，并设置 `client_key` 或 `client_key_path` 其中之一。

#### identity

EAP 身份。

默认使用客户端证书中的身份。

#### server_name

用于验证内层 TLS 服务器证书的服务器名称。

默认使用 `remote_id` 或 `server`。

#### certificate

用于验证内层 TLS 服务器证书的受信任 CA 证书行数组，PEM 格式。

默认使用外层的受信任 CA 证书。

#### certificate_path

用于验证内层 TLS 服务器证书的受信任 CA 证书路径，PEM 格式。

#### client_certificate

客户端证书链行数组，PEM 格式。

#### client_certificate_path

客户端证书链路径，PEM 格式。

#### client_key

客户端私钥行数组，PEM 格式。

#### client_key_path

客户端私钥路径，PEM 格式。

### ike_proposals

strongSwan 格式的 IKE SA 提案列表。

为兼容旧设备，IKE 和 ESP 提案支持 `sha1` 和 `modp1024`，IKE 提案还支持 `prfsha1`。这些算法默认禁用。

与 `post_quantum` 互斥。

### esp_proposals

strongSwan 格式的 ESP（Child SA）提案列表。提案中的密钥交换方式在 Child SA 换钥时生效。

### post_quantum

在 IKE SA 协商中使用 ML-KEM 进行额外密钥交换（[RFC 9370](https://datatracker.ietf.org/doc/html/rfc9370)）。

| 值          | 行为 |
|-------------|------|
| `preferred` | 优先使用混合密钥交换，允许回退到经典密钥交换。 |
| `required`  | 要求使用混合密钥交换。 |

默认禁用。此设置不影响 ESP 提案。

### dpd_interval

探测对端存活状态前的空闲时间，默认为 `2m`。

### ike_lifetime

IKE SA 的最长寿命，默认为 `4h`。

### child_lifetime

Child SA 的最长寿命，默认为 `2h`。

### system

使用系统接口。

需要特权且不能与已有系统接口冲突。

endpoint 会配置接口地址和 MTU，但不会安装操作系统路由或 DNS 设置。

如果禁用，sing-box 将使用内部网络栈。

### name

系统接口的自定义接口名称。

默认使用自动生成的 `ikev2` 接口名称。

### mtu

隧道 MTU。

设置后即使超出 1500 字节路径能承载的大小也会采用（例如巨帧链路），仅在检测到更小的路径 MTU 时下调。

默认使用 1500 字节路径能承载的最大 MTU，检测到更小的路径 MTU 时下调。

### on_demand

允许该 endpoint 在需要时断开连接。

## UDP NAT 字段

参阅 [UDP NAT 字段](/zh/configuration/shared/udp-nat/)。

## 拨号字段

参阅 [拨号字段](/zh/configuration/shared/dial/)。
