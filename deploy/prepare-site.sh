#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
test "$#" -eq 1
case "$1" in /*) ;; *) echo "Use an absolute new output directory" >&2; exit 1;; esac
umask 077
mkdir "$1"
mkdir -p "$1/dist/server"
cp site/worker.mjs "$1/dist/server/index.js"
sha256sum "$1/dist/server/index.js"
