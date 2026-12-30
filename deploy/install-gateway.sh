#!/bin/sh
set -eu
cd "$(dirname "$0")"
test "$(id -u)" = 0
test "$(hostname -s | tr '[:upper:]' '[:lower:]')" = terry
test "$#" -ge 3 && test "$#" -le 7
# Arguments: binary, SHA256, read repo IDs, optional CI repo:branch list, optional upstream origin, optional LAN IP and ingress peer IP.
repos=$3
ci=${4:-}
origin=${5:-http://192.168.68.59:8000}
lan=${6:-}
peer=${7:-}
health_ip=127.0.0.1
if [ -n "$lan" ] || [ -n "$peer" ]; then
 case "$lan" in ''|*[!0-9.]*) echo "Invalid LAN IP" >&2; exit 1;; esac
 case "$peer" in ''|*[!0-9.]*) echo "Invalid ingress IP" >&2; exit 1;; esac
 test "$lan" != "$peer"
 ip -4 -o addr show | grep -F " $lan/" >/dev/null
 health_ip=$lan
 printf "Confirm persistent firewall limits TCP/8192 to the selected proxy and local traffic [yes/no]: " >&2
 IFS= read -r confirmed </dev/tty
 test "$confirmed" = yes
fi
case "$repos" in ''|*[!0-9,]*) echo "Invalid repository IDs" >&2; exit 1;; esac
case "$ci" in *[!A-Za-z0-9._:/,-]*) echo "Invalid CI permissions" >&2; exit 1;; esac
case "$origin" in *[!A-Za-z0-9.:/\-]*) echo "Invalid upstream origin" >&2; exit 1;; esac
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
printf '\nOptional separate Woodpecker admin diagnostics token (empty disables): ' >&2
IFS= read -r diagnostics </dev/tty
stty "$saved" </dev/tty
trap - EXIT HUP INT TERM
printf '\n' >&2
case "$token" in ''|*[!A-Za-z0-9._~-]*) echo "Unsupported token format" >&2; exit 1;; esac
case "$diagnostics" in *[!A-Za-z0-9._~-]*) echo "Unsupported diagnostics token format" >&2; exit 1;; esac
gateway=$(openssl rand -hex 32)
install -d -m 0700 /etc/woodpecker-mcp
printf 'WOODPECKER_URL=%s\nWOODPECKER_TOKEN=%s\nGATEWAY_TOKEN=%s\nWOODPECKER_REPOS=%s\nWOODPECKER_CI_REPOS=%s\nWOODPECKER_DIAGNOSTICS_TOKEN=%s\nWOODPECKER_LAN_IP=%s\nWOODPECKER_INGRESS_IP=%s\n' "$origin" "$token" "$gateway" "$repos" "$ci" "$diagnostics" "$lan" "$peer" > /etc/woodpecker-mcp/gateway.env
unset token diagnostics
install -m 0755 "$1" /usr/local/bin/woodpecker-mcp
install -m 0644 woodpecker-mcp.service /etc/systemd/system/
systemd-analyze verify /etc/systemd/system/woodpecker-mcp.service
systemctl daemon-reload
if [ -n "$lan" ]; then
 # Do not persist LAN mode until the external peer checks pass.
 systemctl start woodpecker-mcp.service
else
 systemctl enable --now woodpecker-mcp.service
fi
for i in 1 2 3 4 5; do
 code=$(curl --noproxy '*' --max-time 3 -s -o /dev/null -w '%{http_code}' "http://$health_ip:8192/health" || true)
 if [ "$code" = 401 ]; then
  if printf 'header = "Authorization: Bearer %s"\n' "$gateway" | curl --noproxy '*' --config - --fail --silent --show-error --max-time 20 "http://$health_ip:8192/health"; then
   printf '\nGateway health accepted. Site token is in root-only gateway.env.\n'
   exit 0
  fi
 fi
 sleep 2
done
systemctl disable --now woodpecker-mcp.service
echo "Gateway acceptance failed; service stopped. Inspect journal before retry." >&2
exit 1
