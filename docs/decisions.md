# Decisions

[한국어](decisions.ko.md)

Each decision with its date and reason. A later decision that replaces one says so.

| Date | Decision | Reason |
| --- | --- | --- |
| 2026-12-13 | Messages and layout are written once in Go and once in Rust, the same files with the same functions; no cgo, no WebAssembly, no JavaScript engine. The official web core resolves the messages on the web. | Native applications draw without a web view; two languages that give the same bits can be checked against each other and against Chrome. |
| 2026-12-13 | Limits are only those of the official core (value depth 1,000, index 10,000, children 10,000). | A rule that the official core lacks makes the kit differ from A2UI ([PRINCIPLES.md](../PRINCIPLES.md), 12). |
| 2026-12-15 | `Layer` stands over a place of the page, and the place `fill` gives its child the whole page as a column. | A layer must hold a whole page as well as a small panel; without `fill` the child had no room. |
| 2026-12-15 | `View` is a place that the application draws; the kit draws nothing in it, and a host without content leaves it empty. | Hosts that refused or failed on a `View` drew the same declaration differently. |
| 2026-12-15 | On the web the root of a screen is in its document before its first show. | A `Layer` opens as a popover, which needs its document. |
| 2026-12-15 | The repository `polyspec/a2ui` is superseded: its whole history is part of this repository, and applications use `polyspec/ui` alone. | Two copies of the resolver and of the layout had begun to differ; one source keeps one result ([PRINCIPLES.md](../PRINCIPLES.md), 16). |
| 2026-12-15 | Text is placed by its glyphs, as `text-box: trim-both cap alphabetic` places it, for every text of the kit; boxes come from their content and padding. The grid of heights holds for the sizes the kit sets: a height or a min-height that a look gives in points, from a token or a declared size (controls, icon boxes, lines, min-heights that hold); a height that comes from text is the CSS result, as Chrome gives it. A line's leading is split as Chrome splits it, the whole half above the line and the rest below; the lines cut off by the trim still overflow their box. | Centering by a fixed line height leaves the glyphs off center wherever a font's ascent and descent differ; a number for one component would only move the error ([PRINCIPLES.md](../PRINCIPLES.md), 13). |
| 2026-12-15 | `tokens.json` is the one default theme; an application's theme lists only the roles that differ, under the kit's role names; a soft color is the soft form of a role. | One owner of each color, no table of other names ([PRINCIPLES.md](../PRINCIPLES.md), 14). |
