#!/usr/bin/env bash
# sync-version.sh — copy package.json's version into mygo.json so the mygo
# build tool stamps the same number the Go code and CI see in APP_VERSION.
set -euo pipefail

cd "$(dirname "$0")/.."

if [ -z "${APP_VERSION:-}" ]; then
  APP_VERSION="$(bash scripts/version.sh)"
fi

if ! command -v jq >/dev/null 2>&1; then
  echo "sync-version.sh: jq is required" >&2
  exit 1
fi

tmp="$(mktemp mygo.json.XXXXXX)"
trap 'rm -f "$tmp"' EXIT
jq --indent 2 --arg v "$APP_VERSION" '.version = $v' mygo.json >"$tmp"
mv "$tmp" mygo.json
trap - EXIT

printf 'mygo.json version -> %s\n' "$APP_VERSION"