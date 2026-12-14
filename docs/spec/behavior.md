# Behavior

[한국어](behavior.ko.md)

What a person does to a screen has the same effect on the web, in Go and in Rust. A component says in [its pieces](components.md#behavior) what a press,
a drag or a word does. This page says the rest, which is the same for all components.

## An act

The kit changes nothing of the application. It tells an act, and the application shows the next screen:

- a property of an element gets a value: `{"at": "/children/0", "set": "value", "to": true}`
- an action runs: `{"at": "/children/1", "action": {"event": {"name": "save"}}}`
- a drag that goes on gives a property a value that may still change: `{"at": "/children/2", "set": "value", "to": 40, "held": true}`

`at` is the `id` of the element, or the way to it from the one that holds it. In a row of a list, `@` and the path of the row follow: `kind@/rows/0`, and
`kind/options@/rows/0` for the options that it shows. What takes the keys, the words that are being written and the places of
scrolling stay from one screen to the next for every element that keeps its `at`.

## The pointer

- The piece that is drawn last at a point is hit. The innermost one around it that takes a press, or is disabled, takes it. A disabled one does nothing.
- A press counts where it ends on the piece on which it began.
- A slider gets the value at the pointer, at the nearest step. A splitter moves by as many points as the pointer, and never below 0.
- A drag gives its value as held at every move, and once without it where the pointer is released, unless that is the value at its start. `change` of the
  element runs only then. A drag that the system cancels gives the value at its start back, as held.
- A wheel scrolls the innermost piece at the pointer that can go on in that direction. A field scrolls its own words first.

## Scrolling

- Only a piece whose `overflow` is `auto` on an axis scrolls on that axis. What is `hidden` only cuts, and never moves.
- A place of scrolling is a whole point.
- What gets the keys by a key, or is written in, is scrolled until it is seen, and no further.

## The keys

| Key | What it does |
| --- | --- |
| Tab, Shift Tab | goes to the next or the last stop of the layer on top, and around at its ends |
| Enter, space | presses what has the keys; in a field, Enter runs its action |
| arrows, Home, End | go among radios, tabs, options and items that stand beside each other, which are one stop; a radio is taken at once |
| arrows, Home, End | change a slider by a step or to an end; an arrow moves a splitter by `move.arrow` |
| up, down | open the options of a select |
| Escape | leaves the layer on top |
| arrows, Page Up, Page Down, Home, End | scroll by `move.scroll`, by a page or to an end, when they do nothing else; in a field only Page Up and Page Down do |

The stop among pieces beside each other is the one with the keys, else the chosen one, else the first. What has the keys is shown with an outline after a key
and in a field, not after a press of the pointer.  A key that is none of these belongs to the
application.

When what has the keys is gone or becomes disabled, the screen keeps the keys and nothing takes them. The next Tab goes to the stop that follows the one
before that place, and the next Shift Tab to the one before it.

The keys, the words that are being written, the open layers and the places of scrolling stay when the application moves a part to another place of its page,
and when its tokens change, such as the colors of a theme.

A screen may be a part of a page that the application draws. Then Tab at its last stop, and Shift Tab at its first one, belong to the application too, and
so does every key while nothing of the part has the keys.

A part has no ground of its own: what the page has there is seen behind it.

A program, such as assistive technology, presses an element and not a point. It does what the press of a person does to it, and a field takes the keys.

## Writing

A field writes its property at every change. A field of a number writes when it is left or at Enter, only when its words are a number, and within `min` and
`max`; otherwise it shows its value again. Writing ends when the field is left or at Enter; when its words were changed, the action `done` of the field runs then, before the one of
Enter. The place of writing itself, with its caret, its selection and its input method, is the one of the host.

## Assistive technology

A piece that a drag changes tells its value, its least and its greatest one. A step that assistive technology asks for changes it as an arrow key does,
by `step` or by `move.arrow`, and runs `change`. It gives the piece no keys.

## Layers

A dialog, a popover and a tooltip stand over the page wherever they are in the tree, in that order. `anchor` is the `at` of the element beside which one
stands: `layer.gap` under it, over it where only there is room, and at least `layer.edge` from the edges of the page. These are [tokens](tokens.md). A layer that opens takes the keys: its
chosen option, else its first field, else its first stop. They go back when it is gone. Escape, or a press beside it, runs its `close`, and that press does
nothing else.

The layers of a part stand over the window and not only over the part: the page of these rules is then the window. The application tells the part where
the window is around it and draws the layers over everything in the window. A press anywhere in the window beside the layer on top leaves that layer.
