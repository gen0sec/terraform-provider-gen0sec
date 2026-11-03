---
page_title: "Smart firewall expressions"
subcategory: ""
description: |-
  The expression language of gen0sec_smart_firewall_rule: syntax, fields, and how rules are evaluated.
---

# Smart firewall expressions

A [`gen0sec_smart_firewall_rule`](../resources/smart_firewall_rule) matches connections with an `expression`, written
in [Wirefilter](https://github.com/cloudflare/wirefilter) syntax, the filter language of Cloudflare's rules:

```hcl
resource "gen0sec_smart_firewall_rule" "ssh" {
  workspace_id = var.workspace_id
  name         = "SSH from outside the office"
  expression   = "tcp.dst_port == 22 and not ip.src in {198.51.100.0/24}"
  action       = "block"
}
```

The expression is checked when a rule is created or its expression changes. An invalid one fails the apply with the
parser's message and the position of the mistake, for example
`Unexpected "AND udp.dst_port eq 53" at position 19`.

## Examples

| Expression | Matches |
|---|---|
| `tcp.dst_port == 22 and not ip.src in {198.51.100.0/24}` | SSH from anywhere but one network |
| `ip.src in {203.0.113.0/24 2001:db8::/32}` | Two networks, IPv4 and IPv6 |
| `tcp.dst_port in {3306 5432 6379 27017}` | Database ports |
| `tcp.dst_port in {8000..8999}` | A port range |
| `ip.src.country in {"KP" "IR"}` | Two countries |
| `ip.src.asn == 64512` | One autonomous system |
| `threat.score >= 80` | Addresses threat intelligence rates 80 or higher |
| `tls.sni wildcard "*.example.com"` | TLS connections to any subdomain of example.com |
| `tls.sni matches "^(www\|api)\.example\.com$"` | A regular expression on the server name |
| `dns.fqdn == "api.stripe.com" or tls.sni == "api.stripe.com"` | Connections to a host by name |
| `ja4 == "t13d1516h2_8daaf6152771_b186095e22b6"` | One TLS client fingerprint |
| `any(ids.sids[*] == 2010935)` | Sources an IDS signature recently fired for |
| `ml.traffic.c2 >= 70` | Sources the traffic model rates likely command-and-control |
| `flow.unique_dst_ports >= 25 and ids.src_home_net == 1` | Internal hosts scanning many ports |
| `edge.policy_violation == 1` | Pod-to-pod traffic a NetworkPolicy does not allow |

In HCL, a `"` inside the expression is written `\"`, and a `\` is written `\\`:

```hcl
expression = "tls.sni matches \"^api\\.example\\.com$\""
```

A heredoc avoids the escaping:

```hcl
expression = <<-EOT
  tls.sni matches "^api\.example\.com$"
EOT
```

## Syntax

### Comparisons

A comparison is a field, an operator and a value. Each operator has a symbol and a word form.

| Operator | Word form | Field types | Meaning |
|---|---|---|---|
| `==` | `eq` | all | Equal |
| `!=` | `ne` | all | Not equal |
| `<` `<=` `>` `>=` | `lt` `le` `gt` `ge` | Int, Ip, Bytes | Ordering |
| `in {...}` | | Int, Ip, Bytes | Any value in the set |
| `&` | `bitwise_and` | Int | Any bit in common (the result is non-zero) |
| `contains` | | Bytes | Contains the value as a substring |
| `matches` | `~` | Bytes | Matches a regular expression |
| `wildcard` | | Bytes | Matches a `*` pattern, ignoring case |
| `strict wildcard` | | Bytes | Matches a `*` pattern, case-sensitive |

A field on its own is not a condition: `edge.policy_violation` is invalid, `edge.policy_violation == 1` is the test.

### Combining conditions

| Operator | Word form |
|---|---|
| `!` | `not` |
| `&&` | `and` |
| `^^` | `xor` |
| `\|\|` | `or` |

`not` binds tightest, then `and`, then `xor`, then `or`. Use parentheses to group:

```
tcp.dst_port == 22 and (ip.src.country == "CN" or threat.score >= 50)
```

Operators are lowercase: `AND` is a syntax error. Write `not (...)` with a space before a parenthesis: `not(...)` is
read as a call to a function named `not`, and refused.

### Sets and ranges

A set is a list of values in braces, separated by spaces, not commas. Integers and addresses take inclusive ranges with
`..`:

```
tcp.dst_port in {80 443 8000..8999}
ip.src in {10.0.0.0/8 192.0.2.10 198.51.100.1..198.51.100.20}
ip.src.country in {"CN" "RU"}
```

### Values

| Type | Written as | Notes |
|---|---|---|
| Int | `443`, `-1`, `0x1bb` | A leading `0` is octal: `0123` is 83, and `08` is an error |
| Ip | `203.0.113.10`, `2001:db8::1` | Unquoted. A network (`203.0.113.0/24`) or range only in a set, with the host bits zero: `ip.src == 203.0.113.0/24` is an error, `ip.src in {203.0.113.0/24}` is the test |
| Bytes | `"text"` | Escapes: `\"`, `\\`, `\xHH` (hex) and `\ooo` (three octal digits) only. `\n` and `\t` are errors: write `\x0a` and `\x09` |
| Bytes, raw | `r"te\xt"`, `r#"say "hi""#` | No escapes; add `#`s when the text contains `"` |
| Bytes, hex | `61:62:63` | Byte values separated by `:`, `-` or `.` |

String comparisons (`==`, `contains`, `in`) are exact and case-sensitive. Use `wildcard` for a case-insensitive match, or
`(?i)` in a regular expression.

### Regular expressions

`matches` runs a regular expression in the Rust `regex` syntax against the field's bytes:

- It finds the pattern anywhere in the value. Anchor with `^` and `$` to match the whole value.
- Backslashes in a quoted pattern reach the regular expression unchanged: `"\d+\.example\.com"` works.
- Character classes and `(?i)` work on ASCII.
- A pattern that compiles to more than 10 MiB is refused.

### Wildcards

`wildcard` and `strict wildcard` match the whole value against a pattern where `*` stands for any run of characters.
`*` is the only special character, and `**` is refused. The pattern is always quoted: `tls.sni wildcard "*.example.com"`.

### Arrays and maps

`ids.sids` is an array of integers. Test its elements with `any` or `all` and `[*]`, or one element by index:

```
any(ids.sids[*] == 2010935)
ids.sids[0] == 2010935
```

`all(...)` is true for an empty or missing array, so `all(ids.sids[*] != 2010935)` also matches connections with no
IDS alerts at all.

`identity.k8s.src_label` and `identity.k8s.dst_label` are maps of pod labels, read by key:

```
identity.k8s.dst_label["app"] == "postgres"
```

### Functions

Only `any` and `all` are available. Functions such as `lower`, `len` or `starts_with` are refused. For a case-insensitive
match, use `wildcard` or `matches "(?i)..."`.

### Limits

An expression is at most 16,384 characters.

## How rules are evaluated

### When

The agent evaluates rules once for each connection event: a new inbound connection, a new outbound connection, and the
completion of the TCP handshake. It does not evaluate every packet. Current agents evaluate TCP connections.

A field is only known once the agent has seen what it comes from. `tls.sni` and `ja4` need the TLS ClientHello, which
may not have arrived when a connection is first evaluated. A rule on them matches at a later event for the same
connection, if there is one.

### Order and the first match

Managed smart firewall rules run first, then the workspace's custom rules by `order`, lowest first. Rules with the same
`order` run in no fixed order between them.

- The first `block` or `allow` rule that matches decides: no later rule is evaluated for that event.
- A `log` rule records the match and evaluation continues.

A `block` rule with a lower `order` than an `allow` rule wins. To exempt traffic from a block, give the `allow` rule the
lower `order`.

### What a block does

A block applies to the connection's later traffic, not to packets that have already passed:

- Traffic from an outside address: the address is banned at the kernel for a period that grows with repeated
  matches.
- Traffic between two workloads, or from a protected internal address to the internet: that source-to-destination
  path is dropped for 5 minutes.

`log` records the match as an event and blocks nothing: use it to try a rule before it blocks.

### Missing values

When a field has no value for a connection (`tls.sni` on traffic without TLS, `ids.alert_count` for a source with no
alerts), a comparison on it is false, with one exception: `!=` is true.

| Expression, field missing | Result |
|---|---|
| `tls.sni == "a.example.com"` | false |
| `tls.sni contains "example"` | false |
| `tls.sni != "a.example.com"` | **true** |
| `not tls.sni == "a.example.com"` | **true** |
| `any(ids.sids[*] == 1)` | false |
| `all(ids.sids[*] == 1)` | **true** |

So `tls.sni != "a.example.com"` matches every connection without TLS too. To mean "TLS to anything but that name",
test that the value is there:

```
tls.sni wildcard "*" and tls.sni != "a.example.com"
```

## Fields

**Types:** Int is a 64-bit integer, Ip an IPv4 or IPv6 address, Bytes a string. There are no booleans: yes/no fields
are Int, 1 or 0. Fractions are scaled to integers, as noted.

The **source** (`ip.src`) is the side that sent the event: the client for an inbound connection, this host for an
outbound one. Fields marked *per source* describe the source address over its recent traffic, and reset after 10
minutes without any.

### Addresses and ports

| Field | Type | Value |
|---|---|---|
| `ip.src` | Ip | Source address |
| `ip.dst` | Ip | Destination address |
| `ip.proto` | Bytes | Transport protocol, lowercase: `"tcp"` |
| `tcp.src_port` | Int | Source port, 0 to 65535. 0 on outbound connection events |
| `tcp.dst_port` | Int | Destination port, 0 to 65535 |

### Location and reputation

These describe the connection's public address: the source's, or the destination's when the source is a private
address.

| Field | Type | Value |
|---|---|---|
| `ip.src.country` | Bytes | ISO 3166-1 alpha-2 country code, uppercase: `"DE"` |
| `ip.src.asn` | Int | Autonomous system number |
| `ip.src.asn_org` | Bytes | Autonomous system's organisation |
| `threat.score` | Int | Threat intelligence reputation, 0 to 100, higher is worse. 0 for an address the feed does not list |
| `threat.advice` | Bytes | The feed's verdict, such as `"block"`. `"allow"` for an address it does not list |

### Names

| Field | Type | Value |
|---|---|---|
| `tls.sni` | Bytes | Server name from the TLS ClientHello, as the client sent it |
| `dns.fqdn` | Bytes | Host name a DNS answer the agent saw resolved to the destination address |

### TLS and TCP fingerprints

[JA4+](https://github.com/FoxIO-LLC/ja4) fingerprints, as strings.

| Field | Type | Value |
|---|---|---|
| `ja4` | Bytes | TLS client (ClientHello) |
| `ja4s` | Bytes | TLS server (ServerHello) |
| `ja4h` | Bytes | HTTP client, from unencrypted HTTP |
| `ja4x` | Bytes | X.509 certificate |
| `ja4t` | Bytes | TCP client (SYN) |
| `ja4ts` | Bytes | TCP server (SYN-ACK) |
| `ja4ssh` | Bytes | SSH session: `c{packets}s{packets}_c{acks}s{acks}_c{bytes}s{bytes}` |
| `ja4l` | Bytes | Client latency: `{latency_us}_{ttl}`, or `{latency_us}_{ttl}_{app_latency_us}` |
| `ja4ls` | Bytes | Server latency, same format |

### Latency

From `ja4l` and `ja4ls`, once the TCP handshake completes. Times are in microseconds (`_us`) or milliseconds (`_ms`,
rounded toward zero). Latencies are one-way: half the round trip.

| Field | Type | Value |
|---|---|---|
| `ja4l.rtt_us` | Int | Client one-way latency |
| `ja4ls.rtt_us` | Int | Server one-way latency |
| `ja4l.ttl` | Int | IP TTL of the client's SYN, 0 to 255 |
| `ja4ls.ttl` | Int | IP TTL of the server's SYN-ACK, 0 to 255 |
| `ja4l.app_rtt_us` | Int | Client one-way latency of the TLS handshake |
| `ja4ls.app_rtt_us` | Int | Server one-way latency of the TLS handshake |
| `ja4l.tcp_app_delta_us` | Int | `ja4l.app_rtt_us - ja4l.rtt_us`, can be negative. A large gap suggests a proxy or relay |
| `ja4l.tcp_app_delta_abs_us` | Int | The same, without its sign |
| `ja4l.tcp_app_delta_ms` | Int | The same, in milliseconds |
| `ja4ls.tcp_app_delta_us`, `ja4ls.tcp_app_delta_abs_us`, `ja4ls.tcp_app_delta_ms` | Int | The same for the server |
| `ja4l.delta_us` | Int | `ja4l.rtt_us - ja4ls.rtt_us`, can be negative |
| `ja4l.delta_abs_us` | Int | The same, without its sign |
| `ja4l.delta_ms` | Int | The same, in milliseconds |

### SSH

From `ja4ssh`, for SSH sessions.

| Field | Type | Value |
|---|---|---|
| `ja4ssh.c2s_pkts`, `ja4ssh.s2c_pkts` | Int | Packets, client to server and server to client |
| `ja4ssh.c2s_acks`, `ja4ssh.s2c_acks` | Int | Bare ACKs, each way |
| `ja4ssh.c2s_bytes`, `ja4ssh.s2c_bytes` | Int | Bytes, each way |

### IDS alerts

Per source, from the agent's intrusion detection. Missing for a source with no alerts in the last 10 minutes.

| Field | Type | Value |
|---|---|---|
| `ids.alert_count` | Int | Alerts |
| `ids.block_count` | Int | Alerts whose signature recommends a block |
| `ids.notice_count` | Int | Notice-level alerts |
| `ids.score` | Int | 0 to 100, from the most severe alert: severity 1 is 100, 2 is 67, 3 is 34, 4 is 1 |
| `ids.severity` | Int | Highest severity number among the alerts (1 is the most severe, so this is the least severe alert) |
| `ids.sids` | Array(Int) | Up to 8 most recent distinct signature IDs |

Whether each address is inside the networks the agent protects. Set on every connection.

| Field | Type | Value |
|---|---|---|
| `ids.src_home_net`, `ids.dst_home_net` | Int | 1 when the address is in the protected (home) networks |
| `ids.src_external_net`, `ids.dst_external_net` | Int | 1 when it is not |
| `ids.src_pod_net`, `ids.dst_pod_net` | Int | 1 when the address is a Kubernetes pod |

### Traffic model

Per source: the traffic model's latest verdict on its earlier connections. Missing when the model is off or has no
verdict for the source in the last 10 minutes. Probabilities are percentages, 0 to 100.

| Field | Type | Value |
|---|---|---|
| `ml.traffic.class` | Bytes | Most likely class: `benign`, `scan`, `bruteforce`, `dos`, `exfil`, `c2` or `malware` |
| `ml.traffic.confidence` | Int | Probability of that class |
| `ml.traffic.benign`, `ml.traffic.scan`, `ml.traffic.bruteforce`, `ml.traffic.dos`, `ml.traffic.exfil`, `ml.traffic.c2`, `ml.traffic.malware` | Int | Probability of each class |
| `ml.jepa.label` | Bytes | Nearest known attack family |
| `ml.jepa.similarity` | Int | Similarity to that family, 0 to 100 |

### Behaviour

Per source, over its recent connections. Set on every connection.

| Field | Type | Value |
|---|---|---|
| `flow.flows_per_min` | Int | Connections per minute. A source's first connection counts as 60 |
| `flow.unique_dst_ports` | Int | Distinct destination ports, up to 1024 |
| `flow.unique_src_ports` | Int | Distinct source ports, up to 1024 |
| `flow.dst_port_entropy` | Int | Spread of destination ports (Shannon entropy in bits) × 100: 420 is 4.2 bits. High for port scans |
| `flow.burstiness` | Int | Variation of the gaps between connections (standard deviation ÷ mean) × 100. 0 until the third connection |

### Kubernetes

From the workload identity and NetworkPolicy data the agent receives. Missing for addresses that are not workloads.

| Field | Type | Value |
|---|---|---|
| `identity.k8s.src_workload`, `identity.k8s.dst_workload` | Bytes | Workload name |
| `identity.k8s.src_namespace`, `identity.k8s.dst_namespace` | Bytes | Namespace |
| `identity.k8s.src_label`, `identity.k8s.dst_label` | Map(Bytes) | Pod labels, by key. Only for traffic between pods on the node's overlay network |
| `edge.declared` | Int | 1 when a NetworkPolicy allows this source-to-destination path |
| `edge.policy_violation` | Int | 1 when a NetworkPolicy governs the destination and does not allow this path |

### Reserved fields

These are accepted in expressions but not filled in by current agents, so a comparison on them is false (and `!=` is
true, see [Missing values](#missing-values)):

`udp.src_port`, `udp.dst_port`, `http.method`, `http.host`, `http.path`, `http.user_agent`, `tls.alpn`,
`ip.dst.country`, `ip.dst.asn`, `ip.dst.asn_org`, `threat.labels`, `ml.flow.label`, `ml.flow.benign`,
`ml.flow.malicious`, `tcp.mss`, `tcp.window_scale`, and `tcp.ttl` and `tcp.window` (always 0). For the TTL, use
`ja4l.ttl`.

## Common mistakes

| Wrong | Error | Right |
|---|---|---|
| `ip.src == 203.0.113.0/24` | `couldn't parse address` | `ip.src in {203.0.113.0/24}` |
| `ip.src == "203.0.113.10"` | `expected ip address character` | `ip.src == 203.0.113.10` |
| `tcp.dst_port in {80, 443}` | `expected digit` | `tcp.dst_port in {80 443}` |
| `tls.sni wildcard *.example.com` | `expected " or r` | `tls.sni wildcard "*.example.com"` |
| `tls.sni strict_wildcard "*.example.com"` | `expected a comparison operator` | `tls.sni strict wildcard "*.example.com"` |
| `not(tcp.dst_port == 22)` | `unsupported function "not"` | `not (tcp.dst_port == 22)` |
| `a == 1 AND b == 2` | `unrecognised input` | `a == 1 and b == 2` |
| `lower(tls.sni) == "x"` | `function "lower" is not available` | `tls.sni wildcard "x"` |
| `ids.sids contains 1` | `cannot perform this operation on type array` | `any(ids.sids[*] == 1)` |
| `edge.policy_violation` | `expected a comparison operator` | `edge.policy_violation == 1` |
| `tls.sni == "a\nb"` | `expected ", xhh or ooo after \` | `tls.sni == "a\x0ab"` |
| `http.user_agent contains "curl("` | `unsupported function "curl"` | `http.user_agent contains "curl\x28"` |

A word followed directly by `(` reads as a function call even inside quotes, so write `(` in a value as `\x28`.

WAF rule fields (`http.request.uri.path`, `http.request.headers`) do not exist here: smart firewall rules see
connections, not HTTP requests.
