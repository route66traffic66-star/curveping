# Changelog

All notable changes to curveping are documented here.

## 1.0.1 - 2027-01-02

- `--listen` and `--port`: listen on a chosen interface or port
  instead of always `0.0.0.0:8518` (the default is unchanged).
- Documentation and wording cleanup.
- linux/arm64 release package, built natively on an ARM runner
  (Raspberry Pi and ARM cloud hosts no longer need Docker or a
  local build).

## 1.0.0 - 2027-01-01

- First release. Latency and packet-loss graphs from one
  package: the `cping` binary plus the five official probe plugins
  (DNS, LDAP, SMTP, SSH, traceroute), embedded SQLite history, a built-in
  Web UI, and multi-site clusters.
