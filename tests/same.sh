#!/bin/sh
# Compares the boxes of Go and of Rust bit by bit: tests/same.sh [file of cases]. Without a file it takes the fixtures.
# What Chrome says does not count here.
set -eu
cd "$(dirname "$0")/.."
go="$PWD/tests/cases/go.tmp" rust="$PWD/tests/cases/rust.tmp"
trap 'rm -f "$go" "$rust"' EXIT
rm -f "$go" "$rust"
if [ $# -gt 0 ]; then CASES=$(cd "$(dirname "$1")" && pwd)/$(basename "$1"); export CASES; fi
(cd packages/go/layout && BOXES=$go CGO_ENABLED=0 go test . -count=1 -run Fixtures >/dev/null) || true
(cd packages/rust && BOXES=$rust cargo test --quiet --release --test layout fixtures >/dev/null 2>&1) || true
for f in "$go" "$rust"; do [ -s "$f" ] || { echo "no boxes in $f: its tests did not run" >&2; exit 1; }; done
sort -o "$go" "$go"
sort -o "$rust" "$rust"
cmp "$go" "$rust" && echo "$(wc -l <"$go" | tr -d ' ') trees: every box of Go and Rust is the same"
