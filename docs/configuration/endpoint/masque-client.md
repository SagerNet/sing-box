# MASQUE Client

!!! question "Since sing-box 1.15.0"

`masque-client` endpoint is an IP proxying over HTTP ([RFC 9484](https://datatracker.ietf.org/doc/html/rfc9484), CONNECT-IP) client.

## Structure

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

  ... // HTTP2 Fields / QUIC Fields
  ... // UDP NAT Fields
  ... // Dial Fields
}
```

!!! note ""

    You can ignore the JSON Array [] tag when the content is only one item

## Fields

### server

==Required==

The server address.

### server_port

==Required==

The server port.

### username

Basic authorization username.

### password

Basic authorization password.

### protocol

Protocol token sent in the HTTP/1.1 `Upgrade` header or the HTTP/2 and HTTP/3 Extended CONNECT `:protocol` pseudo-header.

Defaults to `connect-ip`.

### path

URI template path of the IP proxying resource, may contain the `target` and `ipproto` variables.

`/.well-known/masque/ip/{target}/{ipproto}/` is used by default.

### headers

Extra headers of HTTP request.

### version

HTTP version.

Available values: `1`, `2`, `3`.

`3` is used by default.

When `2`, [QUIC Fields](#quic-fields) are replaced by [HTTP2 Fields](#http2-fields).

### disable_version_fallback

Disable automatic fallback to lower HTTP version.

### http2_connect_mode

Selects the CONNECT request format for HTTP/2, including fallback from HTTP/3.

- `extended` (default) uses Extended CONNECT with [protocol](#protocol) and [path](#path).
- `plain` sends a regular CONNECT request to the host and port. It omits `:protocol`, `:scheme` and `:path` and does not add the `Capsule-Protocol` header.
  Use [headers](#headers) for any headers required by the server.

### capsule_include_context_id

Include Context ID 0 before each IP packet in DATAGRAM capsules. Enabled by default.

Disable this option for servers that send and receive raw IP packets in DATAGRAM capsules.
Native HTTP/3 datagrams always include the Context ID.

### tls

TLS configuration, see [TLS](/configuration/shared/tls/#outbound).

Required for HTTP/3.

### address

Static local tunnel addresses in CIDR notation, for example `192.0.2.2/32` and `2001:db8::2/128`.

If empty, the client requests addresses from the server.
When configured, the client uses these addresses on every connection and ignores address assignments from the server.
The client accepts packets destined for these prefixes in addition to [advertise_routes](#advertise_routes).

### advertise_routes

List of IP prefixes to advertise to the server.

The server will route traffic for these prefixes into this endpoint, where it is handled as inbound traffic.

### system

Use system interface.

Requires privilege and cannot conflict with existing system interfaces.

If disabled, sing-box uses the internal network stack.

### name

Custom interface name for system interface.

An automatically generated `masque` interface name is used by default.

### mtu

Tunnel MTU.

`1280` will be used by default.

### on_demand

Allow the endpoint to be disconnected when necessary.

## HTTP2 Fields

When `version` is `2`.

See [HTTP2 Fields](/configuration/shared/http2/) for details.

## QUIC Fields

When `version` is `3` (default).

See [QUIC Fields](/configuration/shared/quic/) for details.

## UDP NAT Fields

See [UDP NAT Fields](/configuration/shared/udp-nat/) for details.

## Dial Fields

See [Dial Fields](/configuration/shared/dial/) for details.
