#!/bin/sh
set -eu
cd "$(dirname "$0")"
test "$(id -u)" = 0
test "$(hostname -s | tr '[:upper:]' '[:lower:]')" = gary
test "$#" = 2
# Arguments: trusted Terry host public key file, independently verified SHA256 fingerprint.
test "$(ssh-keygen -lf "$1" -E sha256 | awk '{print $2}')" = "$2"
test "$(awk 'NR==1 {print $1}' "$1")" = ssh-ed25519
test "$(wc -l < "$1")" -eq 1
dir=/etc/woodpecker-mcp-tunnel
test -f "$dir/id_ed25519"
test ! -e "$dir/known_hosts"
test ! -e /etc/systemd/system/woodpecker-mcp-tunnel.service
test -z "$(ss -H -ltn 'sport = :8192')"
umask 077
printf '192.168.68.59 %s\n' "$(awk '{print $1, $2}' "$1")" > "$dir/known_hosts"
chgrp woodpecker-mcp-tunnel "$dir/known_hosts"
chmod 0640 "$dir/known_hosts"
install -m 0644 woodpecker-mcp-tunnel.service /etc/systemd/system/
systemd-analyze verify /etc/systemd/system/woodpecker-mcp-tunnel.service
systemctl daemon-reload
systemctl enable --now woodpecker-mcp-tunnel.service
for i in 1 2 3 4 5; do
  code=$(curl --max-time 3 -s -o /dev/null -w '%{http_code}' http://127.0.0.1:8192/health || true)
  if [ "$code" = 401 ]; then echo "Tunnel reached authenticated gateway"; exit 0; fi
  sleep 2
done
systemctl disable --now woodpecker-mcp-tunnel.service
echo "Tunnel acceptance failed; service stopped. Inspect journal before retry." >&2
exit 1
