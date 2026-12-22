---
title: Metrics
description: Metrics options and examples
---

Xray Checker provides Prometheus metrics for monitoring proxy status and performance. For detailed setup instructions, see [Prometheus integration](/integrations/prometheus).

For metric visualization, we recommend using [Grafana](/integrations/grafana).

### xray_proxy_status

Status metric indicating proxy availability:

- Type: Gauge
- Values: 1 (working) or 0 (failed)
- Labels:
  - `protocol`: Proxy protocol (vless/vmess/trojan/shadowsocks/hysteria/socks/http/wireguard)
  - `address`: Server address and port
  - `name`: Proxy configuration name
  - `stable_id`: Stable per-proxy identifier; keeps each series distinct even when names collide, and stays the same across restarts/reorders
  - `sub_name`: Subscription name (parsed from URL fragment or profile-title header)
  - `group_name`: Balancer/group name for grouped proxies (empty for ungrouped)
  - `instance`: Instance name (if configured)

:::tip
See [advanced configuration](/configuration/advanced-conf#instance-labeling) for instance labeling setup.
:::

Example:

```text
# HELP xray_proxy_status Status of proxy connection (1: success, 0: failure)
# TYPE xray_proxy_status gauge
xray_proxy_status{protocol="vless",address="example.com:443",name="proxy1",stable_id="a1b2c3d4e5f67890",sub_name="Premium VPN",group_name="",instance="dc1"} 1
```

### xray_proxy_latency_ms

Latency metric showing connection response time:

- Type: Gauge
- Values: Milliseconds (0 if failed)
- Labels: Same as xray_proxy_status

Example:

```text
# HELP xray_proxy_latency_ms Latency of proxy connection in milliseconds
# TYPE xray_proxy_latency_ms gauge
xray_proxy_latency_ms{protocol="vless",address="example.com:443",name="proxy1",stable_id="a1b2c3d4e5f67890",sub_name="Premium VPN",group_name="",instance="dc1"} 156
```

### xray_proxy_exit_ip

Exit IP seen by the IP check service. Exported after a successful check with `PROXY_CHECK_METHOD=ip`, so traffic leaving through an unexpected route is visible:

- Type: Gauge
- Values: Always 1
- Labels: Same as xray_proxy_status, plus `ip`

### xray_proxy_failure

Reason of the last failed check. Exported only while the proxy is down:

- Type: Gauge
- Values: Always 1
- Labels: Same as xray_proxy_status, plus `reason`:
  - `timeout`: no answer in time
  - `closed`: Xray closed the connection without an answer. Most server-side failures look like this: connection refused or reset, unresolved host name, failed TLS handshake with the proxy server
  - `tls`: TLS error of the check URL, seen through the proxy
  - `invalid_response`: wrong status code, unchanged IP or too few bytes
  - `proxy`: the local Xray inbound is not available
  - `other`: anything else, see the log

### Custom labels

Outbounds in a [JSON subscription](/configuration/subscription#9-custom-metric-labels) may define a `metricsLabels` object. Its entries are added as extra labels on every metric of that proxy, alongside the built-in labels above:

```text
xray_proxy_status{protocol="trojan",address="1.1.1.1:443",name="proxy1",stable_id="a1b2c3d4e5f67890",sub_name="",group_name="",location="Netherlands, Amsterdam",hoster="FreeVDS"} 1
```

Different proxies may carry different label keys; a proxy without `metricsLabels` keeps only the built-in set. Keys are sanitized to valid Prometheus names and cannot override built-in labels. Metrics are rendered from the current proxy set on each scrape, so custom labels can be added, changed, or removed across subscription updates without resetting other series to 0.
