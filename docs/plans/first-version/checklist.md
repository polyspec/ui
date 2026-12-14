# Checklist of the first version

| ID | Task | Deliverables | Verification | State |
| --- | --- | --- | --- | --- |
| T1.1 | The repository has its principles, its plan and checks that run at every commit. The module names are the ones of polyspec/ui. | `PRINCIPLES.md`, `AGENTS.md`, `Makefile`, `scripts/`, `.githooks/` | `make check` | [o] |
| T1.2 | The grid, the space scale, the text steps, the corners, the control sizes and the colors of a theme are one contract with a check. | `docs/spec/tokens.md`, `contracts/ui/tokens.json`, `tests/contract` | `make test-contract` | [o] |
| T1.3 | The general components are data: trees of seven pieces with CSS names. A value outside the tokens, an unknown word or a margin is an error. | `docs/spec/components.md`, `contracts/ui/components.json`, `tests/contract` | `make test-contract` | [o] |
| T1.4 | The web package turns a component and its properties into pieces and draws the pieces with one function. | `packages/ts` | `make test-ts` | [o] |
| T1.5 | A page shows every component in every state, and Chrome measures that every height is on the grid and every middle is one. | `examples/gallery` | `make test-gallery` | [o] |
| T1.6 | Go turns components into the same pieces as the web, for all cases. | `packages/go` | `make test-go` | [o] |
| T1.7 | Rust turns components into the same pieces as the web, for all cases. | `packages/rust` | `make test-rust` | [o] |
| T1.8 | With the same system font, the text of Go, of Rust and of the web has the same width and the same lines. Each measures with the engine that draws it, and a check compares them. | `docs/spec/text.md`, `packages/` | `make test-text` | [ ] |
| T1.9 | Go and Rust draw the pieces with one function each. | `packages/go`, `packages/rust` | `make test-go`, `make test-rust` | [o] |
| T1.10 | Random trees of components have the same boxes, lines and colors in all three. | `tests/random` | `make test-random` | [o] |
| T1.11 | The size of the library is measured in each language, and a check holds it. | `docs/spec/size.md` | `make test-size` | [ ] |
| T1.12 | Go and Rust know which piece is at a point and how far a piece scrolls, as Chrome does. An icon and words that cannot be chosen are never pressed, but what holds them. | `packages/go/act.go`, `packages/rust/src/act.rs` | `make test-random` | [o] |
| T1.13 | A press, a wheel, a key and written text do the same on the web, in Go and in Rust, for every component that takes one. | `docs/spec/behavior.md`, `packages/`, `tests/behavior` | `make test-behavior` | [o] |
| T1.14 | A screen of A2UI messages and data gives the same components on the web, in Go and in Rust, and tells the application every write and event. | `docs/spec/screen.md`, `contracts/ui/catalog.json`, `packages/`, `tests/screen` | `make test-ts`, `make test-go`, `make test-rust` | [o] |
