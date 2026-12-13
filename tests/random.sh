#!/bin/sh
# Compares N new scenarios with the official web core in parts, so that one part fits in memory: tests/random.sh [from] [count].
set -eu
cd "$(dirname "$0")/.."
from=${1:-10000}; end=$((from + ${2:-3000})); part=tests/cases/part.tmp
trap 'rm -f "$part"' EXIT
while [ "$from" -lt "$end" ]; do
  RANDOM_CASES=200 FROM=$from OUT=part.tmp node tests/oracle/generate.mjs >/dev/null
  (cd packages/go && CASES=../../$part CGO_ENABLED=0 go test . -count=1 -run TestCases -v) > tests/cases/log.tmp 2>&1 || { cat tests/cases/log.tmp; exit 1; }
  grep part.tmp tests/cases/log.tmp | sed "s/^/$from /"
  from=$((from + 200))
done
