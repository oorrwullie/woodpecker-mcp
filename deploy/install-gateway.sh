#!/bin/sh
set -eu
cd "$(dirname "$0")"
test "$(id -u)" = 0
test "$(hostname -s | tr '[:upper:]' '[:lower:]')" = terry
test "$#" = 2
# Arguments: absolute validated ARM64 binary path and expected SHA256.
case "$1" in /*) ;; *) exit 1;; esac
test "$(sha256sum "$1" | awk '{print $1}')" = "$2"
test ! -e /usr/local/bin/woodpecker-mcp
test ! -e /etc/woodpecker-mcp
test ! -e /etc/systemd/system/woodpecker-mcp.service
test -z "$(ss -H -ltn 'sport = :8192')"
umask 077
# Read the dedicated upstream token from the terminal, never argv.
printf 'Dedicated Woodpecker API token: ' >&2
saved=$(stty -g </dev/tty)
trap 'stty "$saved" </dev/tty' EXIT HUP INT TERM
stty -echo </dev/tty
IFS= read -r token </dev/tty
stty "$saved" </dev/tty
trap - EXIT HUP INT TERM
printf '\n' >&2
case "$token" in ''|*[!A-Za-z0-9._~-]*) echo "Unsupported token format" >&2; exit 1;; esac
gateway=$(openssl rand -hex 32)
install -d -m 0700 /etc/woodpecker-mcp
printf 'WOODPECKER_URL=http://192.168.68.59:8000\nWOODPECKER_TOKEN=%s\nGATEWAY_TOKEN=%s\nWOODPECKER_REPOS=1\n' "$token" "$gateway" > /etc/woodpecker-mcp/gateway.env
unset token
install -m 0755 "$1" /usr/local/bin/woodpecker-mcp
install -m 0644 woodpecker-mcp.service /etc/systemd/system/
systemd-analyze verify /etc/systemd/system/woodpecker-mcp.service
systemctl daemon-reload
systemctl enable --now woodpecker-mcp.service
for i in 1 2 3 4 5; do
 code=$(curl --max-time 3 -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8192/health || true)
 if [ "$code" = 401 ]; then
  if printf 'header = "Authorization: Bearer %s"\n' "$gateway" | curl --config - --fail --silent --show-error --max-time 20 http://127.0.0.1:8192/health; then
   printf '\nGateway health accepted. Site token is in root-only gateway.env.\n'
   exit 0
  fi
 fi
 sleep 2
done
systemctl disable --now woodpecker-mcp.service
echo "Gateway acceptance failed; service stopped. Inspect journal before retry." >&2
exit 1
