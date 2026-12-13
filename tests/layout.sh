#!/bin/sh
# Compares N random trees in four variants with Chrome: tests/layout.sh [from] [count].
set -eu
cd "$(dirname "$0")/.."
trap 'rm -f tests/cases/trees.tmp tests/cases/boxes.tmp' EXIT
node tests/oracle/random-layout.mjs "${1:-1}" "${2:-500}" tests/cases/trees.tmp
LAYOUT_IN=tests/cases/trees.tmp LAYOUT_OUT=tests/cases/boxes.tmp node tests/oracle/layout.mjs >/dev/null
cd packages/go/layout && CASES=../../../tests/cases/boxes.tmp CGO_ENABLED=0 go test . -count=1 -v
