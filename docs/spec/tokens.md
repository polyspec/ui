# Tokens

[한국어](tokens.ko.md)

`contracts/ui/tokens.json` holds every value that a look may use. A look that uses another value is an error.

- **Grid.** Widths, heights and places are multiples of `unit`, 2 points. A line is 1 point. It is drawn over its box and takes no room, so it moves
  nothing.
- **Middle.** The height of every line of text, icon and control is a multiple of 4, so one stands in the middle of another on the grid. Words in the
  middle of a wider box fill the box and are aligned inside it.
- **Letters.** The empty room that a font puts over and under its letters is cut off, and a line has the same room over its capital letters as under its
  baseline, with the baseline at a whole point. So the middle of a box is the middle of its letters in every font, and no piece is moved by a number.
- **Shares.** When boxes share the room of a row, a column or a grid, each share is rounded down to the grid, and what is left stays at the end. The
  room between boxes that are spread to both ends is such a share, and so is the room before a box in the middle.
- **Space.** Padding and gap are one family and take their values from `space`. There is no margin: a component does not push its neighbours. The
  component that holds others gives the room between them.
- **Text.** A step of `text` is a size together with the height of its line. A text of one line takes a width on the grid: its measured width, rounded up.
- **Size.** `control` holds the heights of what a person presses or writes in, `icon` the sizes of icons, `corner` the corners.
- **Color.** A color has a meaning, not a place: `page`, `panel`, `sunken` and `raised` are grounds, `line` and `edge` are lines, `text`, `soft` and
  `muted` are texts. `part` holds how much of a color a tint shows. A theme gives `light` and `dark` for every color; the values in the contract are the
  default theme.

`line` and `edge` differ on purpose: `line` parts rows of one ground, `edge` ends an object such as a field or a card. A new name needs a new
meaning; two names may have one value in a theme.
