---
icon: material/new-box
---

!!! question "Since sing-box 1.15.0"

# IKEv2

### Structure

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

### Fields

#### endpoint

==Required==

The tag of the [IKEv2 Client Endpoint](/configuration/endpoint/ikev2-client).

Only one IKEv2 DNS server can use each client endpoint.

DNS queries are sent through the endpoint to the DNS servers pushed by the IKEv2 server. Queries under pushed split DNS domains ([RFC 8598](https://datatracker.ietf.org/doc/html/rfc8598)) always use them.

Pushed DNS settings are not installed into the operating system.

#### accept_default_resolvers

Use the pushed DNS servers as default resolvers when no split DNS domains are pushed.

Otherwise, queries outside the pushed split DNS domains return `NXDOMAIN`.

#### accept_search_domain

When enabled, pushed split DNS domains are also used as search domains: single-label queries (for example, `intranet`) are retried with each of them until one resolves.

If every expansion returns `NXDOMAIN`, the original single-label query follows normal default-resolver behavior.

### Example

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
