# Tokens

[한국어](tokens.ko.md)

`contracts/ui/tokens.json` holds every value that a look may use. A look that uses another value is an error.

- **Grid.** The sizes, the padding and the gaps that a look states are multiples of `unit`, 2 points. A line is 1 point. It is drawn over its box and
  takes no room, so it moves nothing. A width that follows from words or from the room is the one that CSS gives, and nobody rounds it.
- **Middle.** The middle is the exact middle, as CSS gives it, and nothing is moved away from it.
- **Letters.** A text is a box as high as its lines, and `align-items: center` puts that box in the middle. Where the letters are in their line is
  up to the font, as in CSS. Nothing is calculated about it.
- **Space.** Padding and gap are one family and take their values from `space`. There is no margin: a component does not push its neighbours. The
  component that holds others gives the room between them.
- **Text.** A step of `text` is a size together with the height of its line.
- **Size.** `control` holds the heights of what a person presses or writes in, `icon` the sizes of icons, `corner` the corners.
- **Layer.** `layer` holds the gap between a layer and its anchor, and the room that it leaves at the edges of the page.
- **Move.** `move` holds how far an arrow moves a splitter, and how far it scrolls.
- **Color.** A color has a meaning, not a place: `page`, `panel`, `sunken` and `raised` are grounds, `line` and `edge` are lines, `text`, `soft` and
  `muted` are texts. `part` holds how much of a color a tint shows. A theme gives `light` and `dark` for every color; the values in the contract are the
  default theme.

`line` and `edge` differ on purpose: `line` parts rows of one ground, `edge` ends an object such as a field or a card. A new name needs a new
meaning; two names may have one value in a theme.
