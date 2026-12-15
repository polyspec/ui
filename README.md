# polyspec/ui

One declaration of a screen, drawn the same on the web, in Go and in Rust. Screens are [A2UI 1.0](https://github.com/a2ui-project/a2ui) messages;
layout is CSS as Chrome computes it. Each language has its own code: no cgo, no WebAssembly, no JavaScript engine. This is not a project of the
authors of A2UI.

One declaration is drawn the same in Chrome, in Go and in Rust; Chrome is the truth that the other two follow. How an application adopts
the kit is in [docs/usage.md](docs/usage.md), the rules in [PRINCIPLES.md](PRINCIPLES.md), the decisions with their dates in
[docs/decisions.md](docs/decisions.md), and the specifications in [docs/spec](docs/spec/screen.md).

| Part | State |
| --- | --- |
| Messages: A2UI 1.0 messages and data to a tree of nodes, in Go, Rust and on the web (the official web core) | works |
| Layout: CSS flex, grid and block boxes to positions and sizes, in Go and Rust, as Chrome lays them out | works |
| Components: 35 components in `contracts/ui/components.json`, each a tree of pieces with CSS looks and states | works |
| Tokens: one default theme in `contracts/ui/tokens.json` (colors in light and dark, text, space, lines, corners, icons, motion) | works |
| Drawing: the web package draws pieces as elements of a document; Go and Rust paint them on a `Canvas` that the application gives | works |
| Behavior: pointer, wheel and keys do the same in Chrome, Go and Rust (`tests/behavior`) | works |
| Fonts, the measuring of text, icons and what a `View` shows | given by the application |

`make check` runs the checks of documents, sources and messages; `make test` runs the contract, the gallery in Chrome, the behavior and the
random screens in the three languages.

- `contracts/a2ui`: schemas, catalogs and cases of the official project, unchanged.
- `tests/oracle`: runs the official web core and writes its answers to `tests/cases`. Every language reads the same case files.
- `contracts/layout`: the layout fixtures of Taffy, and the trees in which this project once differed. `tests/oracle/layout.mjs` has Chrome lay them out and writes the boxes to `tests/cases/layout`.
- `contracts/a2ui/examples`: the example surfaces of the official project. `tests/oracle/components.mjs` shows them with the official components in
  Chrome, and writes the elements, their styles and their boxes to `tests/cases/components`, as a reference.

```sh
(cd tests/oracle && npm ci --ignore-scripts)
node tests/oracle/generate.mjs --check  # the cases are the answers of the official core
node tests/oracle/xid.mjs --check            # the tables of identifiers are the ones of Unicode in Node
node tests/oracle/components.mjs --check     # the example surfaces are the ones of the official components in Chrome
node tests/oracle/layout.mjs --check         # the boxes are the ones of the installed Chrome
(cd packages/go && CGO_ENABLED=0 go test ./...)  # the official cases, 40 random ones, the limits, and all boxes
(cd packages/rust && cargo test --release)        # the same, in Rust
tests/same.sh                                # the boxes of Go and of Rust are the same, bit by bit
tests/random.sh 10000 3000                   # 3,000 new random cases: the official core, Go and Rust
tests/layout.sh 10000 2000                   # 2,000 new random trees of boxes, against Chrome
node tests/oracle/shrink.mjs 10000 2000      # the same, and the smallest form of each tree that differs
```

## Known differences from the official web core

- `null` and a missing value are one.
- A value that is bound above a written path is told as changed; the web core changes its data in place and misses it.
- An error of a tree that exists only inside a message is not told.
- An array written past its end holds `null` in between, and a template shows these rows; the web core skips them.
- Names of 0.9 without `@` (`checks`, `accessibility`, `metadata`, `catalogId`) have no special meaning in a component.
- Rules of a catalog about which component may hold which are not read. No catalog of the official project has them.
- A catalog with `pattern`, `patternProperties` or `multipleOf` is refused; the web core ignores these words without a notice.
- Data that looks like a binding or a call but has more keys reaches a function unchanged; the web core drops the other keys.
- A function that shows a value runs once; the web core runs it twice when its component comes.
- Functions are synchronous. Calls of functions between the agent and the renderer are not written yet.

## Limits

Only the ones of the official core: the parts of a dynamic value nest up to 1,000, an index ends at 10,000, and a list shows up
to 10,000 children. Nothing else has a limit, and no depth of the input ends the program: Rust takes more stack when it needs it.

## Layout

The aim is the result of Chrome, exactly: lengths are steps of 1/64 px, and every division rounds where the browser rounds.
A box is measured from the border box of its parent. The size of every box is found in one file, `space.go` and `space.rs`, whose
functions follow the ones of Blink and name them; the layouts of blocks, lines and grids only describe the room that they offer.
When a tree differs, one of these functions is wrong: there is no rule for a single case.
All fixtures are equal. Of 80,000 new random trees 5 differ, all of them grids with `aspect-ratio`: seeds 147628, 151104, 153224, 156557 and
159162 of `GRID=1 RATIO=1`.
Both languages have the same files with the same functions, and give the same bits for every box.

Not supported: floats, `contain`, `flex-wrap: balance`, named grid lines and areas, vertical writing, `-webkit-` values of
`text-align`, and an absolute box whose containing block is not its parent.
