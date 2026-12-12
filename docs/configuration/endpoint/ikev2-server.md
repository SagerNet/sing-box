# IKEv2 Server

!!! question "Since sing-box 1.15.0"

`ikev2-server` endpoint is an IKEv2/IPsec ([RFC 7296](https://datatracker.ietf.org/doc/html/rfc7296)) server.

## Structure

```json
{
  "type": "ikev2-server",
  "tag": "ikev2-server",

  ... // Listen Fields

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

  ... // UDP NAT Fields
}
```

## Listen Fields

See [Listen Fields](/configuration/shared/listen/) for details. `udp_timeout` is part of the [UDP NAT Fields](#udp-nat-fields) below.

`listen_port` is the UDP port for IKE, `500` by default.

Native IKEv2 clients, such as those of iOS, macOS and Windows, only connect to the default ports.

!!! note "Windows"

    If Windows proposes only the 1024-bit MODP group, it cannot connect with the default server proposals.
    The following command configures Windows to use a stronger group.

    ```powershell
    Set-VpnConnectionIPsecConfiguration -ConnectionName <name> -AuthenticationTransformConstants GCMAES256 -CipherTransformConstants GCMAES256 -EncryptionMethod AES256 -IntegrityCheckMethod SHA256 -DHGroup Group14 -PfsGroup None -Force
    ```

## Fields

### nat_traversal_port

UDP port for NAT traversal ([RFC 3948](https://datatracker.ietf.org/doc/html/rfc3948)).

`4500` is used by default.

If equal to `listen_port`, only that port is used, and clients must use NAT traversal framing from the first message.

### tcp_encapsulation

Also accept connections over TCP ([RFC 9329](https://datatracker.ietf.org/doc/html/rfc9329)).

### tcp_port

TCP port for `tcp_encapsulation`.

`4500` is used by default.

### local_id

IKE identity of the server, see [local_id](/configuration/endpoint/ikev2-client/#local_id) of the IKEv2 client for the format.

The certificate identity is used by default.

Without a certificate, the local address the client connects to is used by default.

With a certificate, it must match the certificate.

Clients that specify a remote identity must use this value.

### certificate

Server certificate chain line array, in PEM format.

### certificate_path

The path to server certificate chain, in PEM format.

### key

Server private key line array, in PEM format.

### key_path

The path to server private key, in PEM format.

### certificate_provider

A string or an object.

When string, the tag of a shared [Certificate Provider](/configuration/shared/certificate-provider/).

When object, an inline certificate provider. See [Certificate Provider](/configuration/shared/certificate-provider/) for available types and fields.

Conflict with `certificate`, `certificate_path`, `key` and `key_path`.

The certificate is requested with the domain name identity requested by the client (its `remote_id`) as the server name.
When the client requests no identity or a non-domain identity, the server name is empty,
so the provider must serve a certificate without one, for example [default_server_name](/configuration/shared/certificate-provider/acme/#default_server_name) of the ACME provider.

### pre_shared_key

Accept clients authenticated with this pre-shared key.

At least one of `pre_shared_key`, `users`, `client_certificate` or `client_certificate_path`, and `eap_tls` must be set.

### users

Accept EAP-MSCHAPv2 users.

Requires a server certificate.

### client_certificate

Trusted CA certificate line array to verify client certificates, in PEM format.

Accept clients authenticated with IKEv2 certificate authentication.

Requires a server certificate.

### client_certificate_path

The path to trusted CA certificates to verify client certificates, in PEM format.

### eap_tls

Accept clients authenticated with EAP-TLS.

The server certificate is used as the inner TLS server certificate.

To verify EAP-TLS client certificates, set either `eap_tls.client_certificate` or `eap_tls.client_certificate_path`.

#### client_certificate

Trusted CA certificate line array to verify client certificates, in PEM format.

#### client_certificate_path

The path to trusted CA certificates to verify client certificates, in PEM format.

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

### address

==Required==

List of IP prefixes of the tunnel network.

The address of the prefix is used by the server itself, other addresses in the prefix are assigned to clients.

### advertise_routes

List of IP prefixes to advertise to clients, in addition to the tunnel network.

Traffic from clients to other destinations is rejected.

All addresses are advertised by default.

### dns

DNS server addresses to push to clients.

### split_dns_domains

List of split DNS domains to push to clients ([RFC 8598](https://datatracker.ietf.org/doc/html/rfc8598)).

Names under these domains are resolved with the pushed DNS servers.

Requires `dns`.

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

When set, it is used even if a 1500-byte path cannot carry it (for example, on jumbo-frame links).

By default, the largest MTU that fits a 1500-byte path is used.

In either case, when a smaller path MTU is detected for a client, it is lowered for that client only.

## UDP NAT Fields

See [UDP NAT Fields](/configuration/shared/udp-nat/) for details.
