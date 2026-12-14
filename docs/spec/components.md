# Components

[한국어](components.ko.md)

`contracts/ui/components.json` holds every component as data. A language needs code for the seven pieces, not for a component.

A component has `about`, its properties in `props`, and a tree of pieces in `root`. A property has a `type` and may have a `default`; a `choice` lists its
`values`, and its first or stated value is the default. Types: `text`, `number`, `boolean`, `icon`, `length`, `space`, `padding`, `choice`, `options`
(a list of `value`, `label`, `icon` and `note`), `blocks` (paragraphs with `kind` and `runs`), `child`, `children` and `action`.

No component is named `Surface`: A2UI has that word for a whole screen.

## Pieces

| Piece | What it is |
| --- | --- |
| `box` | holds other pieces, may have a ground and lines |
| `text` | words, or `runs` of words |
| `icon` | a drawing of one color |
| `field` | a place to write in |
| `image` | a picture |
| `slot` | the place of the component's `child` or `children`; `css` gives its components a share of the room |
| `view` | a place that the application draws |

A piece has `css`, and may have `when`, `each`, `variants` and `children`.

## Values

A value is written as it is, or read:

- `{"prop": "size"}` is the property, with `"map"` the value that the map gives for it.
- `{"item": "label"}` is a part of the current item of `each`. `item.selected` is true for the item whose `value` is the `value` of the component.
- `{"color": "accent", "part": 0.15}` is a tint: that part of the color over what is behind it.
- `{"part": {"prop": "value"}}` is a share of the room, from 0 to 1. With `from` and `to` it is the place of the value between them, and `rest` is what
  is left.
- `{"hue": {"prop": "seed"}}` is the color of `hue` in the tokens whose place is the sum of the code points of the text, modulo the length of the list.
- `{"chosen": "label"}` is a part of the option whose `value` is the `value` of the component.

A piece with `"each": "options"` is repeated for every item of that property. A piece with `when` exists only while all its conditions are true. A
condition compares a property, an `item.` part or the `state` (`hover`, `focus`) with a value or a list of values; `true` and `false` ask whether it holds
something. Variants are applied in their order over `css`, a later one over an earlier one.

## CSS

Names and meanings are the ones of CSS. Lengths are points on the grid, `padding` and `borderWidth` always have four sides in the order of CSS, and every
box is a flex container unless it says `grid`. `margin` does not exist. These words stand for a token or for what CSS needs several properties for:

| Word | Meaning |
| --- | --- |
| `textStyle` | a step of `text`: font size and line height |
| `borderRadius`, `fontWeight`, `fontFamily`, `boxShadow` | the names of the tokens |
| `borderColor`, `borderWidth` | a line inside the edge of the box. It is drawn last and takes no room |
| `divide` | a line between every two children, in that color. It takes no room |
| `outline: focus` | the mark of the piece that takes the keys: a line of 2 points in the color `focus` at half, whose middle is the edge of the piece; its corners are round when those of the piece are |
| `theme` | the piece and what is in it take the colors of the theme of that name, which the application gives |
| `userSelect: text` | a person can choose and copy the words; other words cannot be chosen |
| `animation: turn` | one turn every second |
| `gridTemplateColumns: {"repeat": 160}` | as many columns of at least that width as fit, of one width |

A picture and an icon fill the box of their piece and move nothing: the box has the size that is stated, before the picture comes and without it.

What is disabled has words and marks in `muted` and a filled ground in `raised`, and does not answer the pointer. No color of a component is seen
through another one by an opacity: engines do not agree on what that means for a whole group.

A `weight` of 0 is no weight.

## Boxes

Go and Rust lay the same pieces out with the same words: `Place` gives a node of the layout package for every piece, and the engine that draws the words
measures them. `tests/pieces/boxes.json` holds the boxes that Chrome gives to the pieces, and both languages must give the same ones.

## Behavior

`role`, `label` and `checked` tell assistive tools what a piece is. A `listitem` that is `checked` is the current one of its list. A host shows them each piece with a `role` under its `label`, or else under its words,
and each text that no such piece with a `press` holds, in the order of the page. Their press is the press of a person. `press` runs an `action`, or sets a property: `"to": "not"` turns it, `"add"`
and `"take"` change it by a step up to `max` or down to `min`, any other `to` is written. The piece has the value that a press will write, so a host only
writes it. `open` shows the options of a property to take one. `drag` sets the value by its place, or with an `axis` by points. `value` is what an option
stands for, also while it is disabled. A field writes the property
that `set` names, with `number` only a number within its ends, and `enter` runs an action. `escape` is what leaving a layer does. A piece of a component
that is `disabled` has none of these, but `disabled`. `anchor` is the element beside which a layer stands, or `page` for all of it. What a person does with
these is in [behavior](behavior.md).

## Rules

- Words that a component closely holds, such as the ones of a button, are aligned to the center: what their width was rounded up by is on both sides.
- A run never changes the height of its line.
- The size of a component never depends on its place. A component that should take the rest of a row gets `weight`, as in A2UI.
- A component is general. What one application needs is a composition of these, written by that application.
- A new component is added only when no composition gives its look or its behavior.
