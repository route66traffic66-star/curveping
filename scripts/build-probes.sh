#!/bin/sh
# Build the five official probers into a probes/ tree for the release package:
#
#   scripts/build-probes.sh [OUTDIR]     (default: dist-probes)
#
# OUTDIR/probes/<name>/{manifest.json,probe} for dns, ldap, smtp, ssh and
# traceroute — the layout curveping loads by default. ldap (Go) and
# traceroute (Rust) are compiled static for the baseline CPU of
# CPING_ARCH (amd64 by default: GOAMD64=v1, Rust target-cpu=x86-64;
# arm64: armv8-a baseline), the same baseline promise as the cping
# binary itself; the release workflow checks both before publishing.
# The three script probers are copied as they
# are; they need python3, ruby and bash on the machine that runs them,
# and curveping says so in Settings -> Plugins when one is missing.
set -eu

out=${1:-dist-probes}
here=$(cd "$(dirname "$0")/.." && pwd)
dest="$out/probes"
case "$dest" in /*) ;; *) dest="$here/$dest" ;; esac

rm -rf "$dest"
mkdir -p "$dest"
for name in dns ldap smtp ssh traceroute; do
  mkdir -p "$dest/$name"
  install -m 0644 "$here/plugins/$name/manifest.json" "$dest/$name/manifest.json"
done
for name in dns smtp ssh; do
  install -m 0755 "$here/plugins/$name/probe" "$dest/$name/probe"
done

arch=${CPING_ARCH:-amd64}
case "$arch" in
  amd64) rust_target=x86_64-unknown-linux-musl; rust_cpu=x86-64 ;;
  arm64) rust_target=aarch64-unknown-linux-musl; rust_cpu=generic ;;
  *) echo "unsupported CPING_ARCH: $arch" >&2; exit 1 ;;
esac

# ldap: pure Go, static, baseline CPU.
if [ "$arch" = amd64 ]; then
  (cd "$here/plugins/ldap" && CGO_ENABLED=0 GOOS=linux GOARCH=amd64 GOAMD64=v1 "${GO:-go}" build -trimpath -ldflags '-s -w' -o "$dest/ldap/probe" .)
else
  (cd "$here/plugins/ldap" && CGO_ENABLED=0 GOOS=linux GOARCH=arm64 "${GO:-go}" build -trimpath -ldflags '-s -w' -o "$dest/ldap/probe" .)
fi

# traceroute: Rust, musl static, baseline CPU.
(cd "$here/plugins/traceroute" && \
  RUSTFLAGS="-C target-cpu=$rust_cpu" \
  CARGO_TARGET_X86_64_UNKNOWN_LINUX_MUSL_LINKER="${MUSL_CC:-musl-gcc}" \
  CARGO_TARGET_AARCH64_UNKNOWN_LINUX_MUSL_LINKER="${MUSL_CC:-musl-gcc}" \
  "${CARGO:-cargo}" build --release --locked --target "$rust_target")
install -m 0755 "$here/plugins/traceroute/target/$rust_target/release/probe" "$dest/traceroute/probe"

echo "built $dest (dns ldap smtp ssh traceroute)"
