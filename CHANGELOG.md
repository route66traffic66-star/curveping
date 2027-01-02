# Changelog

All notable changes to curveping are documented here.

## 1.1.1 - 2027-01-02

- The README, the introductions, the guide and `--help` name the address a new
  installation opens at, `http://localhost:8518`. They said `https://`, which
  does not answer while HTTPS is off.
- The session cookie is marked `Secure` again behind an HTTPS proxy that is not
  named with `--trusted-proxy`, as it was in 1.0.1.
- An expired certificate given with `--tls-cert` no longer keeps curveping from
  starting. It is served, with a warning in the log and under
  **Settings → HTTPS**.

## 1.1.0 - 2027-01-02

- HTTPS built in, on the same port, **off by default**. Turn it on under
  **Settings → HTTPS** or start with `--tls`: a self-signed certificate that
  curveping makes and renews itself (the browser warns once), and `http://`
  is sent on to `https://`. Your own certificate goes in on the same page or
  with `--tls-cert` / `--tls-key`; `--http` keeps plain HTTP.
- `--localhost`, and `--listen` with a loopback address, stay plain HTTP, for the
  reverse proxy in front. Health checks (`/api/version`), Zabbix and cluster
  followers set up with an `http://` address go on working when HTTPS is on.
- The address printed at start is the one `--listen` names, not always
  `localhost`.
- A cluster leader with a self-signed certificate puts its key's fingerprint into
  the join code, so a follower can join it at its `https://` address and knows it
  again.
- Hardening from an audit: cluster role changes and target validation are
  stricter under concurrency and `--public-only`, and `--check` labels a
  missing plugin runtime as skipped.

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
