#!/usr/bin/env bash
# Runs the tests of internal/app that are too heavy for the race detector: all of
# those in the files that call skipsUnderRace or checksEffectsApart, which skip
# themselves there. Usage: scripts/test-without-race.sh [go test flags...]
set -euo pipefail
cd "$(dirname "$0")/.."
files="$(grep -lE '(skipsUnderRace|checksEffectsApart)\(t\)' internal/app/*_test.go)"
names="$(sed -nE 's/^func (Test[A-Za-z0-9_]+)\(.*/\1/p' $files | paste -sd'|' -)"
test -n "$names"
exec go test "$@" -run "^(${names})\$" ./internal/app
