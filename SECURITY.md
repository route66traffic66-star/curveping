# Security policy

## Supported versions

Only the latest release of curveping gets security fixes. Upgrading is a binary swap;
the data directory stays compatible.

## Reporting a vulnerability

Please report privately, not in a public issue: on GitHub open the
repository's **Security** tab and choose **Report a vulnerability**. Include the
version (`curveping --version`), how it is deployed (binary, service or container,
behind a proxy or not), and steps to reproduce.

You should get a first answer within 7 days. Fixed issues are listed in the
release notes of the version that fixes them, with credit if you want it.

## Scope and known design choices

- A new installation serves HTTPS with a self-signed certificate; one that existed
  before keeps plain HTTP until HTTPS is turned on (Settings → HTTPS, or `--tls`).
  Use your own certificate, or a reverse proxy with one, when curveping is reachable
  beyond a trusted network.
- With HTTPS on, pages and everything that carries a password or a session are
  served over HTTPS only. `/api/version`, `/api/stats` and the cluster calls, which
  bring a token or code of their own or need none, are also answered over plain HTTP.
- Release archives carry SHA-256 checksums (`SHA256SUMS`).
- Dependencies and the Go toolchain are checked with `govulncheck`, and the code
  with `staticcheck`, on every push; `govulncheck` also runs weekly.
- Pass the login password through `CURVEPING_PASSWD` or `passwd-file=`, not
  `passwd=`: command-line arguments are visible to every local account.
