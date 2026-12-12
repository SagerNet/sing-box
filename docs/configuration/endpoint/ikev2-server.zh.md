# IKEv2 服务器

!!! question "自 sing-box 1.15.0 起"

`ikev2-server` endpoint 是一个 IKEv2/IPsec（[RFC 7296](https://datatracker.ietf.org/doc/html/rfc7296)）服务器。

## 结构

```json
{
  "type": "ikev2-server",
  "tag": "ikev2-server",

  ... // 监听字段

  "nat_traversal_port": 4500,
  "tcp_encapsulation": false,
  "tcp_port": 4500,
  "local_id": "",
  "certificate": [],
  "certificate_path": "",
  "key": [],
  "key_path": "",
  "certificate_provider": "",
  "pre_shared_key": "",
  "users": [
    {
      "username": "",
      "password": ""
    }
  ],
  "client_certificate": [],
  "client_certificate_path": "",
  "eap_tls": {
    "client_certificate": [],
    "client_certificate_path": ""
  },
  "ike_proposals": [],
  "esp_proposals": [],
  "post_quantum": "",
  "dpd_interval": "2m",
  "ike_lifetime": "4h",
  "child_lifetime": "2h",
  "address": [],
  "advertise_routes": [],
  "dns": [],
  "split_dns_domains": [],
  "system": false,
  "name": "",
  "mtu": 0,

  ... // UDP NAT 字段
}
```

## 监听字段

参阅 [监听字段](/zh/configuration/shared/listen/)。`udp_timeout` 属于下方的 [UDP NAT 字段](#udp-nat-字段)。

`listen_port` 是 IKE 使用的 UDP 端口，默认为 `500`。

iOS、macOS 和 Windows 等系统自带的 IKEv2 客户端只会连接默认端口。

!!! note "Windows"

    如果 Windows 只提议 1024 位 MODP 组，则无法与使用默认提案的服务器建立连接。
    以下命令将 Windows 配置为使用更强的组。

    ```powershell
    Set-VpnConnectionIPsecConfiguration -ConnectionName <name> -AuthenticationTransformConstants GCMAES256 -CipherTransformConstants GCMAES256 -EncryptionMethod AES256 -IntegrityCheckMethod SHA256 -DHGroup Group14 -PfsGroup None -Force
    ```

## 字段

### nat_traversal_port

NAT 穿越使用的 UDP 端口（[RFC 3948](https://datatracker.ietf.org/doc/html/rfc3948)）。

默认使用 `4500`。

如果与 `listen_port` 相同，则只使用该端口，客户端必须从第一条消息开始使用 NAT 穿越封装。

### tcp_encapsulation

同时接受 TCP 连接（[RFC 9329](https://datatracker.ietf.org/doc/html/rfc9329)）。

### tcp_port

`tcp_encapsulation` 使用的 TCP 端口。

默认使用 `4500`。

### local_id

服务器的 IKE 身份，格式参阅 IKEv2 客户端的 [local_id](/zh/configuration/endpoint/ikev2-client/#local_id)。

默认使用证书中的身份。

没有证书时，默认使用客户端所连接的本地地址。

有证书时，必须与证书匹配。

指定了远端身份的客户端必须使用此值。

### certificate

服务器证书链行数组，PEM 格式。

### certificate_path

服务器证书链路径，PEM 格式。

### key

服务器私钥行数组，PEM 格式。

### key_path

服务器私钥路径，PEM 格式。

### certificate_provider

字符串或对象。

为字符串时，共享[证书提供者](/zh/configuration/shared/certificate-provider/)的标签。

为对象时，内联的证书提供者。可用类型和字段参阅[证书提供者](/zh/configuration/shared/certificate-provider/)。

与 `certificate`、`certificate_path`、`key` 和 `key_path` 冲突。

证书按客户端请求的域名身份（客户端的 `remote_id`）作为服务器名称获取。
客户端未请求身份或请求的不是域名身份时，服务器名称为空，
此时证书提供者必须能在没有服务器名称时提供证书，例如 ACME 提供者的 [default_server_name](/zh/configuration/shared/certificate-provider/acme/#default_server_name)。

### pre_shared_key

接受使用此预共享密钥认证的客户端。

`pre_shared_key`、`users`、`client_certificate` 或 `client_certificate_path`、`eap_tls` 至少需要设置其一。

### users

接受 EAP-MSCHAPv2 用户。

需要服务器证书。

### client_certificate

用于验证客户端证书的受信任 CA 证书行数组，PEM 格式。

接受使用 IKEv2 证书认证的客户端。

需要服务器证书。

### client_certificate_path

用于验证客户端证书的受信任 CA 证书路径，PEM 格式。

### eap_tls

接受使用 EAP-TLS 认证的客户端。

服务器证书同时用作内层 TLS 服务器证书。

必须设置 `eap_tls.client_certificate` 或 `eap_tls.client_certificate_path` 其中之一，用于验证 EAP-TLS 客户端证书。

#### client_certificate

用于验证客户端证书的受信任 CA 证书行数组，PEM 格式。

#### client_certificate_path

用于验证客户端证书的受信任 CA 证书路径，PEM 格式。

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

### address

==必填==

隧道网络的 IP 前缀列表。

前缀中的地址由服务器自己使用，前缀内的其他地址分配给客户端。

### advertise_routes

除隧道网络外，向客户端声明的 IP 前缀列表。

客户端发往其他目的地址的流量会被拒绝。

默认声明全部地址。

### dns

推送给客户端的 DNS 服务器地址。

### split_dns_domains

推送给客户端的分流 DNS 域名列表（[RFC 8598](https://datatracker.ietf.org/doc/html/rfc8598)）。

这些域名下的名称使用推送的 DNS 服务器解析。

需要 `dns`。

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

设置后即使超出 1500 字节路径能承载的大小也会采用（例如巨帧链路）。

默认使用 1500 字节路径能承载的最大 MTU。

无论是否设置，检测到某个客户端的路径 MTU 更小时，只对该客户端下调。

## UDP NAT 字段

参阅 [UDP NAT 字段](/zh/configuration/shared/udp-nat/)。
