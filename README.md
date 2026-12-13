# polyspec/a2ui

Resolves [A2UI 1.0](https://github.com/a2ui-project/a2ui) messages in Go and in Rust, each in its own language: no cgo, no WebAssembly, no JavaScript engine.
The same messages and the same data give the same tree in every language. This is not a project of the authors of A2UI.

| Part | State |
| --- | --- |
| `packages/go`: messages and data to a tree of nodes | works |
| `packages/rust`: the same | not written |
| Layout: the tree to positions and sizes, equal to CSS in a browser | not written |

- `contracts/a2ui`: schemas, catalogs and cases of the official project, unchanged.
- `tests/oracle`: runs the official web core and writes its answers to `tests/cases`. Every language reads the same case files.

```sh
(cd tests/oracle && npm ci --ignore-scripts)
node tests/oracle/generate.mjs --check       # the cases are the answers of the official core
(cd packages/go && CGO_ENABLED=0 go test .)  # the official and 40 random cases
tests/random.sh 10000 3000                   # 3,000 new random cases
```

## Known differences from the official web core

- `null` and a missing value are one.
- A value that is bound above a written path is told as changed; the web core changes its data in place and misses it.
- An error of a tree that exists only inside a message is not told.
- An array written past its end holds `null` in between, and a template shows these rows; the web core skips them.
- Properties are not checked against the schema of their component yet, so a literal of a wrong type is not rejected.
- Functions are synchronous. Calls of functions between the agent and the renderer are not written yet.
