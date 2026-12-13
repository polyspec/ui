#!/bin/sh
# Gives new scenarios to the official web core, Go and Rust, and compares all three: tests/random.sh [from] [count].
# Go and Rust must also agree on the order of changes and on the text of errors. The parts are small so that each fits in memory.
set -eu
cd "$(dirname "$0")/.."
root=$(pwd)
from=${1:-10000}; end=$((from + ${2:-3000})); cases=$root/tests/cases
trap 'rm -f "$cases"/*.tmp' EXIT
while [ "$from" -lt "$end" ]; do
  RANDOM_CASES=200 FROM=$from OUT=part.tmp node tests/oracle/generate.mjs >/dev/null
  for part in part wrong; do
    export CASES="$cases/$part.tmp" ANSWERS="$cases"
    (cd packages/go && CGO_ENABLED=0 go test . -count=1 -run TestCases -v) > "$cases/log.tmp" 2>&1 || { cat "$cases/log.tmp"; exit 1; }
    [ -n "${ONLY_GO:-}" ] || (cd packages/rust && cargo test --release --test cases) > "$cases/log.tmp" 2>&1 || { cat "$cases/log.tmp"; exit 1; }
    for file in official.json random.json limits.json wrong.json $part.tmp; do
      [ -n "${ONLY_GO:-}" ] || cmp "$cases/$file.go.tmp" "$cases/$file.rust.tmp"
    done
    echo "$from $part: $(grep -c . "$cases/$part.tmp.go.tmp") lines are equal"
  done
  from=$((from + 200))
done
