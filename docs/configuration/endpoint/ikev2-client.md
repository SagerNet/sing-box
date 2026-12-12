# IKEv2 Client

!!! question "Since sing-box 1.15.0"

`ikev2-client` endpoint is an IKEv2/IPsec ([RFC 7296](https://datatracker.ietf.org/doc/html/rfc7296)) client.

## Structure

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

  ... // UDP NAT Fields
  ... // Dial Fields
}
```

## Fields

### server

==Required==

The server address.

### server_port

Initial port for the selected transport. Defaults to `500` for `udp` and `4500` for `udp_encapsulation` and `tcp`.

### transport

| Value               | Behavior |
|---------------------|----------|
| `udp`               | Start on `server_port`, then switch to `nat_traversal_port` ([RFC 3948](https://datatracker.ietf.org/doc/html/rfc3948)). |
| `udp_encapsulation` | Use UDP encapsulation on `server_port` from the first message. |
| `tcp`               | Use TCP encapsulation on `server_port` ([RFC 9329](https://datatracker.ietf.org/doc/html/rfc9329)). |

Defaults to `udp`.

### nat_traversal_port

UDP port for NAT traversal. Only available with `udp`. Defaults to `4500`.

If set to the same port as `server_port`, UDP encapsulation starts with the first message.

### tcp_fallback

Retry over TCP if the `udp` or `udp_encapsulation` transport fails during connection setup.

Disabled by default.

### tcp_fallback_port

TCP port to use when `tcp_fallback` is enabled. Defaults to `4500`.

### local_id

IKE identity of the client.

| Format                                     | Identity type    |
|--------------------------------------------|------------------|
| IP address                                 | `ID_IPV4_ADDR` / `ID_IPV6_ADDR` |
| Domain name, or `@` followed by a domain   | `ID_FQDN`        |
| Email address, or `@@` followed by a value | `ID_RFC822_ADDR` |
| `@#` followed by hexadecimal digits        | `ID_KEY_ID`      |
| `dn:` followed by a distinguished name     | `ID_DER_ASN1_DN` |
| `%null`                                    | `ID_NULL`        |

A distinguished name is written in the order of the certificate subject, as printed by `openssl x509 -subject`, for example `dn:C=US, O=Example, CN=client`.

The default is the certificate identity for certificate authentication, the EAP identity for EAP-TLS, `username` for EAP-MSCHAPv2, and a random key ID for a pre-shared key.

When authenticating with a certificate, it must match the certificate.

### remote_id

IKE identity of the server, in the same format as `local_id`.

When set, the server must authenticate with this identity.

By default, the server certificate must be valid for `server`.

### certificate

Trusted CA certificate line array to verify the server certificate, in PEM format.

If empty, the trusted CA certificates configured in [Certificate](/configuration/certificate/) are used.

The server certificate is not verified with a pre-shared key.

### certificate_path

The path to trusted CA certificates to verify the server certificate, in PEM format.

### pre_shared_key

Authenticate with a pre-shared key.

The server is authenticated with the same key.

Exactly one of `pre_shared_key`, `username`, `client_certificate` or `client_certificate_path`, and `eap_tls` must be set.

### username

EAP-MSCHAPv2 username.

### password

EAP-MSCHAPv2 password.

### client_certificate

Client certificate chain line array for IKEv2 certificate authentication, in PEM format.

### client_certificate_path

The path to client certificate chain for IKEv2 certificate authentication, in PEM format.

### client_key

Client private key line array for IKEv2 certificate authentication, in PEM format.

### client_key_path

The path to client private key for IKEv2 certificate authentication, in PEM format.

### eap_tls

Authenticate with EAP-TLS.

Set either `client_certificate` or `client_certificate_path` and either `client_key` or `client_key_path` within `eap_tls`.

#### identity

EAP identity.

The client certificate identity is used by default.

#### server_name

Server name to verify the inner TLS server certificate.

`remote_id`, or `server`, is used by default.

#### certificate

Trusted CA certificate line array to verify the inner TLS server certificate, in PEM format.

The outer trusted CA certificates are used by default.

#### certificate_path

The path to trusted CA certificates to verify the inner TLS server certificate, in PEM format.

#### client_certificate

Client certificate chain line array, in PEM format.

#### client_certificate_path

The path to client certificate chain, in PEM format.

#### client_key

Client private key line array, in PEM format.

#### client_key_path

The path to client private key, in PEM format.

### ike_proposals

IKE SA proposals in strongSwan format.

For older peers, IKE and ESP proposals support `sha1` and `modp1024`. IKE proposals also support `prfsha1`. These algorithms are disabled by default.

Mutually exclusive with `post_quantum`.

### esp_proposals

ESP (Child SA) proposals in strongSwan format. Key exchange methods in these proposals apply when rekeying a Child SA.

### post_quantum

Use ML-KEM as an additional key exchange for the IKE SA ([RFC 9370](https://datatracker.ietf.org/doc/html/rfc9370)).

| Value       | Behavior |
|-------------|----------|
| `preferred` | Prefer hybrid key exchange and allow classical key exchange. |
| `required`  | Require hybrid key exchange. |

Disabled by default. This setting does not change the ESP proposals.

### dpd_interval

Idle interval before probing the peer. Defaults to `2m`.

### ike_lifetime

Maximum lifetime of an IKE SA. Defaults to `4h`.

### child_lifetime

Maximum lifetime of a Child SA. Defaults to `2h`.

### system

Use system interface.

Requires privilege and cannot conflict with existing system interfaces.

The endpoint configures interface addresses and MTU but does not install
operating-system routes or DNS settings.

If disabled, sing-box uses the internal network stack.

### name

Custom interface name for system interface.

An automatically generated `ikev2` interface name is used by default.

### mtu

Tunnel MTU.

When set, it is used even if a 1500-byte path cannot carry it (for example, on jumbo-frame links), and is lowered only when a smaller path MTU is detected.

By default, the largest MTU that fits a 1500-byte path is used, and is lowered when a smaller path MTU is detected.

### on_demand

Allow the endpoint to be disconnected when necessary.

## UDP NAT Fields

See [UDP NAT Fields](/configuration/shared/udp-nat/) for details.

## Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
