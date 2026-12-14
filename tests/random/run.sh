#!/bin/sh
# Random screens must have the same boxes and the same marks, and do the same at every step, in Chrome, Go and Rust: tests/random/run.sh [first seed] [last seed]
set -eu
cd "$(dirname "$0")/../.."
mkdir -p var
cases="$PWD/var/random.json"
for seed in $(seq "${1:-101}" "${2:-105}"); do
  echo "seed $seed"
  SEED=$seed DEPTH=$((3 + seed % 4)) OUT="$cases" node tests/pieces/boxes.mjs
  (cd packages/go && CASES="$cases" CGO_ENABLED=0 go test -count=1 -run TestPlaceAndPaint .)
  (cd packages/rust && CASES="$cases" cargo test --quiet --release --test place)
  SEED=$seed COUNT=150 OUT="$cases" node tests/behavior/make.mjs
  (cd packages/go && CASES="$cases" CGO_ENABLED=0 go test -count=1 -run TestBehavior .)
  (cd packages/rust && CASES="$cases" cargo test --quiet --release --test session)
done
