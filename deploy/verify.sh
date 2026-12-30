#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
test -z "$(git status --porcelain)"
git rev-parse HEAD
git rev-parse HEAD^{tree}
export GOTOOLCHAIN=local
export GOFLAGS=-mod=readonly
go version
node --version
test -z "$(gofmt -l .)"
go test ./...
CGO_ENABLED=1 go test -race ./...
go vet ./...
go build -o /dev/null ./...
for script in deploy/*.sh; do sh -n "$script"; done
node --test site/worker.test.mjs
python3 -B deploy/test-commission-laptop.py
test -z "$(git status --porcelain)"
echo "Gateway verification passed"
