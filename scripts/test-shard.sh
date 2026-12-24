#!/usr/bin/env bash
# Runs one shard of a package's tests, so a slow package can be spread over
# several CI jobs. Usage: scripts/test-shard.sh <package> <shard> <shards> [go test flags...]
# Shard numbers start at 1. Tests are dealt out by position in `go test -list`,
# so every test lands in exactly one shard and the split is stable between runs.
set -euo pipefail
pkg="$1"; shard="$2"; shards="$3"; shift 3
if [ "$shards" -le 1 ]; then
  exec go test "$@" "$pkg"
fi
names="$(go test -list '^Test' "$pkg" | grep -E '^Test' | awk -v n="$shards" -v k="$shard" '(NR - 1) % n == k - 1' | paste -sd'|' -)"
if [ -z "$names" ]; then
  echo "no tests in shard $shard/$shards of $pkg"
  exit 0
fi
exec go test "$@" -run "^(${names})\$" "$pkg"
