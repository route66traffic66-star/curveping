#!/bin/sh
# Map CURVEPING_* env vars to flags, for runners that can set env but not a command
# (Docker Desktop, NAS container managers, RouterOS /container).
# Command-line args are kept and come last, so they win over env on conflict.
set -e

# curveping loads probers from ./probes by default. The image keeps the five
# official ones in /usr/local/share/curveping/probes (outside the /data
# volume); link them in unless /data already has a probes directory of
# its own (yours wins, same rules). A read-only /data just means no
# plugins, which Settings -> Plugins then says.
if [ ! -e ./probes ] && [ ! -L ./probes ]; then
  ln -s /usr/local/share/curveping/probes ./probes 2>/dev/null || true
fi

case "${CURVEPING_ZABBIX:-}" in
  1|true|TRUE|yes|on) set -- --zabbix "$@" ;;
esac

if [ -n "${CURVEPING_DAYS:-}" ]; then
  set -- "--days=${CURVEPING_DAYS}" "$@"
fi

# CURVEPING_USER / CURVEPING_PASSWD / CURVEPING_PASSWD_FILE are read by curveping itself
# from the environment. They are not turned into user=/passwd= arguments here:
# a process's arguments are readable by everyone on the host (ps), its
# environment is not.

exec cping "$@"
