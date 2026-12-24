#!/usr/bin/env bash
# version.sh — print the single source of truth for the app version.
#
# The version lives in package.json. Builds, workflows and scripts read it
# through this script (or APP_VERSION exported from it); nothing else should
# hard-code a version number.
set -euo pipefail

cd "$(dirname "$0")/.."

if ! command -v jq >/dev/null 2>&1; then
  echo "version.sh: jq is required" >&2
  exit 1
fi

version="$(jq -r '.version // empty' package.json)"
if [ -z "$version" ] || [ "$version" = "null" ]; then
  echo "version.sh: package.json has no version" >&2
  exit 1
fi

printf '%s\n' "$version"