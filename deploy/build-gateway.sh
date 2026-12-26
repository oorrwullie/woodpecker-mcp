#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
test "$#" -eq 1
case "$1" in /*) ;; *) echo "Use absolute new output directory" >&2; exit 1;; esac
test "$(go env GOARCH)" = arm64
test "$(go env GOOS)" = linux
test -z "$(git status --porcelain)"
sh deploy/verify.sh
umask 077
mkdir "$1"
CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -trimpath -o "$1/woodpecker-mcp" .
git rev-parse HEAD > "$1/commit"
git rev-parse HEAD^{tree} > "$1/tree"
(cd "$1"; sha256sum woodpecker-mcp > SHA256SUMS; cat commit tree SHA256SUMS)
sh deploy/prepare-site.sh "$1/site"
