# First version

[한국어](plan.ko.md)

One declaration of a screen, drawn the same on the web, in Go and in Rust, by a library small enough to read. An application gives
messages of [A2UI](https://a2ui.org/), its data and its theme. It writes no position and no drawing code.

The layers, each with one owner:

| Layer | What it holds | Where |
| --- | --- | --- |
| Screen | which component stands in which, and which data it shows | the application, as A2UI |
| Components | the general components, each a tree of seven pieces, as data | `contracts/ui/components.json` |
| Tokens | the grid, the space scale, the text steps, the corners, the colors of a theme | `contracts/ui/tokens.json` |
| Layout | CSS flex, grid and block boxes, as Chrome lays them out | `packages/go/layout`, `packages/rust/src/layout`, and the browser itself on the web |
| Text | the width, the lines and the glyphs of a text | one measurement for all languages |
| Drawing | boxes, lines, texts, icons and images | one drawing function in each language |

A new component is a change of data. It needs no code in any language.

The order: the contracts, the web, where the browser shows an error soonest, then Go and Rust with the same cases, then random trees that all
three lay out and draw. Text stays open until it is measured: its sameness is the largest risk of this plan.
