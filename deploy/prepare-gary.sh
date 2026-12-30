#!/bin/sh
set -eu
test "$(id -u)" = 0
test "$(hostname -s | tr '[:upper:]' '[:lower:]')" = gary
name=woodpecker-mcp-tunnel
dir=/etc/woodpecker-mcp-tunnel
# Refuse existing identities rather than overwrite keys.
! getent passwd "$name" >/dev/null
test ! -e "$dir"
test ! -e /etc/systemd/system/woodpecker-mcp-tunnel.service
command -v ssh >/dev/null
command -v ssh-keygen >/dev/null
test -z "$(ss -H -ltn 'sport = :8192')"
useradd --system --user-group --no-create-home --home-dir /nonexistent --shell /usr/sbin/nologin "$name"
install -d -o root -g "$name" -m 0750 "$dir"
umask 077
ssh-keygen -q -t ed25519 -N '' -C woodpecker-mcp-temporary -f "$dir/id_ed25519"
chown "$name:$name" "$dir/id_ed25519"
chmod 0600 "$dir/id_ed25519"
cat "$dir/id_ed25519.pub"
echo "Transfer only this public key to Terry. No tunnel started."
