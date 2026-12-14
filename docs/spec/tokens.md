# Tokens

[한국어](tokens.ko.md)

`contracts/ui/tokens.json` holds every value that a look may use. A look that uses another value is an error.

- **Grid.** Widths, heights and places are multiples of `unit`, 2 points. A line is 1 point. It is drawn over its box and takes no room, so it moves
  nothing.
- **Middle.** The middle is the exact middle, and nothing is moved away from it. Every size is a multiple of 2, so the middle is at a whole point. It may
  be between two steps of the grid: the grid holds for sizes, padding and gaps.
- **Letters.** The empty room that a font puts over and under its letters counts for nothing. The baseline is `(line height + cap height) / 2` under the
  top of its line, rounded down to half a point. So capital letters are in the middle, small letters a little lower and syllable blocks a little higher,
  and the mean of the three is the middle to half a point in every font. No piece is moved by a number.
- **Shares.** When boxes share the room of a row, a column or a grid, each share is rounded down to the grid, and what is left stays at the end. The
  room between boxes that are spread to both ends is such a share.
- **Space.** Padding and gap are one family and take their values from `space`. There is no margin: a component does not push its neighbours. The
  component that holds others gives the room between them.
- **Text.** A step of `text` is a size together with the height of its line. A text of one line takes a width on the grid: its measured width, rounded up.
- **Size.** `control` holds the heights of what a person presses or writes in, `icon` the sizes of icons, `corner` the corners.
- **Color.** A color has a meaning, not a place: `page`, `panel`, `sunken` and `raised` are grounds, `line` and `edge` are lines, `text`, `soft` and
  `muted` are texts. `part` holds how much of a color a tint shows. A theme gives `light` and `dark` for every color; the values in the contract are the
  default theme.

`line` and `edge` differ on purpose: `line` parts rows of one ground, `edge` ends an object such as a field or a card. A new name needs a new
meaning; two names may have one value in a theme.
