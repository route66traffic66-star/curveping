# curveping by HTTP

Zabbix 7.0 template for [curveping](https://github.com/route66traffic66-star/curveping), a
single-binary latency monitor that keeps every probe sample and charts the
latency *distribution*.

Zabbix's own `icmpping` reports whether a host answers and its average
latency. curveping adds the shape: median, p90 and p99 latency, packet loss, and
loss bursts flagged with a robust z-score. This template brings those numbers
into Zabbix for graphs, correlation and your own triggers. curveping keeps doing
the measuring; Zabbix only reads a summary.

## What you get

For every curveping target, discovered automatically:

| Item | Key | Units |
|---|---|---|
| median latency | `curveping.p50[<id>]` | ms |
| p90 latency | `curveping.p90[<id>]` | ms |
| p99 latency | `curveping.p99[<id>]` | ms |
| packet loss | `curveping.loss[<id>]` | % |
| loss bursts | `curveping.bursts[<id>]` | count |

All values cover the last 5 minutes and are refreshed every minute by a single
HTTP request. Items are keyed by curveping's numeric target id, so renaming a
target in curveping keeps its history.

- **Graph**: `latency p50 / p90 / p99` per target, three lines on one chart.
- **Triggers**:
  - `packet loss over 20% for 5m` (Warning);
  - `loss burst flagged` (Info), suppressed while the loss trigger is active,
    so a dead target raises one problem, not two;
  - `no data from {$CURVEPING.URL} for 5m` (Warning), on the template itself:
    curveping unreachable, wrong token, or started without `--zabbix`.

A target with no replies in the window (down, or a slow target with no round
yet) gets no latency values rather than zeros.

## Setup

**1. Start curveping with `--zabbix`.** It is off by default. `--zabbix` needs a
token of at least 16 characters, given through the environment or a file,
never on the command line:

```bash
openssl rand -hex 24 > /etc/curveping.zabbix-token && chmod 600 /etc/curveping.zabbix-token
CURVEPING_ZABBIX_TOKEN_FILE=/etc/curveping.zabbix-token ./cping --zabbix user=admin
# or: CURVEPING_ZABBIX_TOKEN=<token> ./cping --zabbix ...
# Docker: -e CURVEPING_ZABBIX=1 -e CURVEPING_ZABBIX_TOKEN=<token>
```

curveping logs `zabbix: on` when it starts. Check it from the Zabbix server or
proxy:

```bash
curl -H "Authorization: Bearer $(cat /etc/curveping.zabbix-token)" http://<curveping-host>:8518/api/stats
```

With HTTPS on, `https://` works too and does not send the token in clear text; add
`-k` for a self-signed certificate. The template does not check certificates.

You should see `{"window_sec":300,"targets":[...]}`. A `401` means the token is
wrong; a `404` means curveping was started without `--zabbix`.

**2. Import the template.** *Data collection → Templates → Import*, choose
`template_curveping.yaml`.

**3. Create a host and link the template.** *Data collection → Hosts → Create
host*, any name (for example `curveping`), link **curveping by HTTP**. No interface
is needed: the server or proxy polls curveping over HTTP.

**4. Set the two macros** on the host's *Macros* tab:

| Macro | Value |
|---|---|
| `{$CURVEPING.URL}` | `http://<curveping-host>:8518`, or `https://…` with HTTPS on; no trailing slash |
| `{$CURVEPING.TOKEN}` | the token from step 1 (secret text) |

**5. Check.** Within a minute, *Monitoring → Latest data* for the host shows
one set of items per curveping target. If not, open *Data collection → Hosts →
Items* and look at `curveping: Get stats` for the error.

## Notes

- The stats API is read-only and returns only target ids, names and the
  numbers above: no hosts, ports, versions or raw samples.
- Wrong tokens are rate-limited per address like wrong passwords.
- curveping itself never alerts. The triggers here are Zabbix's; tune their
  thresholds in the template to taste.
- Adding a target in curveping adds it here at the next poll; a target removed in
  curveping is cleaned up by Zabbix's discovery lifetime.
