# Adopting the kit

[한국어](usage.ko.md)

An application describes each screen as one [A2UI](https://a2ui.org/) 1.0 `createSurface` message with the catalog `polyspec:ui` and gives it
data. The kit resolves the message and the data to [components](spec/components.md), lays the pieces out as Chrome does and draws them. The
same message and the same data give the same boxes on the web, in Go and in Rust ([PRINCIPLES.md](../PRINCIPLES.md), 11).

## What the application gives

The kit knows no application ([PRINCIPLES.md](../PRINCIPLES.md), 8). Every language asks the application for the same few things:

| What | Web (`Drawer` host) | Go | Rust |
| --- | --- | --- | --- |
| Fonts | the families `sans` and `mono` of the `Drawer` | the `Measure` function and `Canvas.Text` | the `Measure` closure and `Canvas::text` |
| Measuring of text | the browser | `Measure(words, width) (w, h, baseline, capital)` | `Measure`: `(w, h, baseline, capital)` |
| Icons | `icon(name)`: a view box and the inside of an svg in `currentColor` | `Canvas.Icon` | `Canvas::icon` |
| Pictures | the browser | `Canvas.Image` | `Canvas::image` |
| What a `View` shows | `view(source, place)`, optional | `Canvas.View` | `Canvas::view` |
| Colors of its themes | `themes` | `View.Themes` | `View` |
| What a person did | the `tell` callback of the `Screen` | `Screen.Do` gives `Told` | `Screen::act` gives `Told` |

A canvas draws pieces at their boxes: `Shadow`, `Fill`, `Border`, `Text`, `Icon`, `Image`, `Field`, `View` and `Clip`
(`packages/go/paint.go`, `packages/rust/src/paint.rs`). A box is final when the canvas gets it; the canvas never moves or resizes it.
`Text` gets the line box of the words: the host lays the lines with its text engine from the top of the box, as the engine lays
them, with no offset, and computes nothing. `Words.Cut` is how far the line box reaches past the glyph box that layout used; a host
ignores it. On the web the browser does the same by `text-box: trim-both cap alphabetic`.

## Theme

`contracts/ui/tokens.json` is the one default theme: the colors of every role in light and dark, the text styles, space, lines, corners,
icons and motion. An application states a theme only as the roles whose value differs from the default, under the kit's role names (`page`,
`panel`, `sunken`, `raised`, `line`, `edge`, `text`, `soft`, `muted`, `accent`, `onAccent`, `focus`, `ok`, `warn`, `danger`, `scrim`, and the
`hue` list). A soft color is the kit's soft form of a role (a `part` of it over what lies behind), never a color of its own.
There is no table that maps other names onto the roles ([PRINCIPLES.md](../PRINCIPLES.md), 14).

## A screen

1. Build the screen from the message: `new Screen(id, contracts.components, contracts.catalog, tell, failed)` on the web,
   `NewScreen(id, ComponentsContract, CatalogContract)` in Go, `Screen::new(id, &components, CATALOG)` in Rust.
2. Give the message once with its first data as `dataModel` (`receive` / `Receive`), and every later state as data (`give` / `Give`).
   What a person wrote stays where the application changed nothing.
3. Take the tree of now (`element()` / `Element()`), show it at a width (`Live.show` on the web, `Session.Show` in Go and Rust) and paint it
   (`Session.Paint`, and `PaintLayers` for the layers of a part).
4. Hand what a person did back: pointer, wheel and keys go to the `Session` (`Down`, `Up`, `Wheel`, `Key`, `Write`, `Press`, …); the acts
   it returns go to the `Screen` (`Do` / `act`), which tells the changed values and the events. After the application ran an event, it calls
   `taken` / `Taken` so the screen shows the data of the application again.

An application may keep its own names in `@metadata.extensions` of a component, for example the names by which its commands and checks find
an element; the kit carries them and reads none.

## View and Layer

- A `View` is a place that the application draws, such as a terminal or a page of the web. The kit gives it its box and draws nothing in it;
  a host without anything to show there leaves the place empty.
- A `Layer` stands over a place of the page (`center`, `top`, `top-end`, `bottom-end` or `fill`). On the web the root of the screen must be in
  its document before the screen is first shown, because the layer opens as a popover of that document.

## Packages

- Web: `make web` writes the whole web package as one file, `packages/ts/dist/web.js`, with `web.LICENSE.txt`. An application copies it by a
  target of its own Makefile, never by hand ([PRINCIPLES.md](../PRINCIPLES.md), 16). The file exports `contracts`, `Screen`, `Live`,
  `Expander` and `Drawer`.
- Go: the module `github.com/polyspec/ui/packages/go`, with no cgo; the contracts are embedded as `ComponentsContract`, `TokensContract` and
  `CatalogContract`, and the layout is the package `layout`.
- Rust: the crate `polyspec-ui`; the contracts are `COMPONENTS`, `TOKENS` and `CATALOG`, and the layout is the module `layout`.

## A minimal example

Web:

```js
import { contracts, Screen, Live, Expander, Drawer } from "./web.js";

const expander = new Expander(contracts.components, contracts.tokens);
const drawer = new Drawer(document, contracts.tokens, { icon: (name) => icons[name] }, { sans: "system-ui", mono: "monospace" });
const root = document.createElement("div");
root.className = "ui";
document.body.append(root); // before the first show, so a Layer has its document
let screen;
screen = new Screen("main", contracts.components, contracts.catalog, (told) => live.show(screen.element()), console.error);
const live = new Live(root, expander, drawer, (act) => screen.do(act));
screen.receive({ version: "1.0", createSurface: { surfaceId: "main", catalogId: contracts.catalog.catalogId, components, dataModel: data } });
live.show(screen.element());
```

Go:

```go
screen, err := kit.NewScreen("main", kit.ComponentsContract, kit.CatalogContract)
expander, err := kit.NewExpander(kit.ComponentsContract, kit.TokensContract)
session := kit.NewSession(expander, measure) // measure: the text of the application
screen.Receive(message)                      // the createSurface message with its dataModel
session.Show(screen.Element(), width, height)
session.Paint(canvas)                        // canvas: the kit.Canvas of the application
```

Rust:

```rust
let mut screen = Screen::new("main", &components, CATALOG)?;
let expander = Rc::new(Expander::new(&components, &tokens)?);
let mut session = Session::new(expander, measure);
screen.receive(&[message]);
session.show(&screen.element().unwrap_or(Value::Null), width, height)?;
session.paint(&mut canvas)?;
```

## Checks

`make check` runs the checks of documents, sources and messages; `make test` runs the contract, every component in Chrome, the behavior and
random screens in Chrome, Go and Rust. A change of a component is followed by `make pieces` and `make behavior`, which write the cases again.
