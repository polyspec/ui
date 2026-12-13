package layout

import "math"

// strut is a set of margins that collapse into one: the largest, less the largest negative one.
type strut struct{ up, down float64 }

func (s strut) add(margin float64) strut {
	return strut{math.Max(s.up, margin), math.Min(s.down, margin)}
}

func (s strut) join(o strut) strut { return strut{math.Max(s.up, o.up), math.Min(s.down, o.down)} }

func (s strut) value() float64 { return s.up + s.down }

// stacks says whether the margins of a box may collapse with those of its children.
func (n *Node) stacks() bool {
	return n.Style.Display == "block" && !hides(n.Style.Overflow[X]) && !hides(n.Style.Overflow[Y]) && (n.Style.AlignContent == "" || n.Style.AlignContent == "normal")
}

func flows(n *Node) bool {
	return n.Style.Display != "none" && n.Style.Position != "absolute" && n.Style.Position != "fixed"
}

// block stacks the children from the top, each as wide as the box.
func (n *Node) block(in input) output {
	f, size := n.outer(in)
	size = n.fill(&f, size)
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline && !in.collapse {
		return output{size: size, baseline: unknown}
	}
	start := 0
	if n.Style.RTL {
		start = 1
	}
	if !known(size[X]) {
		size[X] = atLeast(clamp(n.contentWidth(in, &f), f.min[X], f.max[X]), f.edge[X])
		if !known(size[Y]) {
			size = n.fill(&f, size)
		}
	}
	base := n.base(&f, in, size)
	inner := pair{math.Max(0, size[X]-f.inset[X]), base[Y]}
	room := pair{inner[X], or(base[Y], maxContent)}
	out := output{baseline: unknown}
	top := f.border[Y][0] + f.padding[Y][0] + f.gutter[Y][0]
	collapse := in.collapse && n.stacks()
	above := collapse && top == 0 // the margins of the first children leave through the top
	y, pending := 0.0, strut{}
	type place struct {
		*Node
		frame
		y     float64
		size  pair
		loose bool
	}
	var places []place
	for _, c := range n.Children {
		if c.Style.Display == "none" {
			if in.final {
				c.hide()
			}
			continue
		}
		if !flows(c) {
			at := y
			if !above {
				at += pending.value()
			}
			places = append(places, place{Node: c, y: at})
			continue
		}
		b := box(c, inner, room)
		if c.Style.Size[Y].Unit == Stretch && known(inner[Y]) {
			// A margin that can leave through an edge of the parent takes nothing from the height.
			b.size[Y] = inner[Y]
			if !collapse || top > 0 {
				b.size[Y] -= b.margin[Y][0]
			}
			if !collapse || f.inset[Y] > top {
				b.size[Y] -= b.margin[Y][1]
			}
			b.size[Y] = math.Max(b.size[Y], b.edge[Y])
		}
		b.size = c.fill(&b, b.size)
		want := input{parent: inner, room: room, collapse: true, baseline: in.baseline || in.final}
		want.known = pair{clamp(b.size[X], b.min[X], b.max[X]), unknown}
		if c.Style.Size[Y].Unit == Stretch {
			want.known[Y] = clamp(b.size[Y], b.min[Y], b.max[Y])
		}
		want.room[X] = math.Max(0, room[X]-b.margin.sum()[X])
		if !known(want.known[X]) {
			if word := n.selfJustified(c); word == "" || word == "normal" || word == "auto" || word == "stretch" {
				want.known[X] = atLeast(clamp(want.room[X], b.min[X], b.max[X]), b.edge[X])
			} else {
				fit := c.word(FitContent, X, want.room[X])
				want.known[X] = atLeast(clamp(fit, b.min[X], b.max[X]), b.edge[X])
			}
		}
		got := c.compute(want)
		own := pending.add(b.margin[Y][0]).join(got.above)
		if got.through {
			pending = own.join(got.below).add(b.margin[Y][1])
			at := y
			if !above {
				at += own.value()
			}
			places = append(places, place{c, b, at, got.size, true})
			continue
		}
		if above {
			out.above, above = own, false
		} else {
			y += own.value()
		}
		places = append(places, place{c, b, y, got.size, !known(b.size[Y])})
		if !known(out.baseline) && known(got.baseline) {
			out.baseline = top + y + got.baseline
		}
		y += got.size[Y]
		pending = strut{}.add(b.margin[Y][1]).join(got.below)
	}
	fixed := known(size[Y]) && known(in.known[Y]) || known(f.size[Y])
	bottom := f.inset[Y] - top
	switch {
	case above && bottom == 0 && orZero(size[Y]) == 0 && !(orZero(f.min[Y]) > 0):
		out.through, out.above = true, pending
	case above:
		out.above = pending
	case collapse && bottom == 0 && !fixed:
		out.below = pending
		if least := orZero(f.min[Y]); least > y || f.max[Y] < y { // a limit stands between the margins
			out.below = strut{}
		}
	default:
		y += pending.value()
	}
	if !known(size[Y]) {
		size[Y] = atLeast(clamp(y+f.inset[Y], f.min[Y], f.max[Y]), f.edge[Y])
	}
	out.size = size
	if !in.final {
		return out
	}
	shift := blockShift(n.Style.AlignContent, size[Y]-f.inset[Y]-y)
	for _, p := range places {
		at := top + p.y + shift
		if !flows(p.Node) {
			n.outOfFlow(&f, size, p.Node, at, start)
			continue
		}
		p.compute(input{known: p.size, parent: inner, room: p.size, loose: [2]bool{false, p.loose}, final: true, collapse: true})
		free := inner[X] - p.size[X] - p.margin.sum()[X]
		x := f.border[X][0] + f.padding[X][0] + f.gutter[X][0] + p.margin[X][0]
		a, b := p.Style.Margin[X][0].Unit == Auto, p.Style.Margin[X][1].Unit == Auto
		switch {
		case a && b && free > 0:
			x += unit(free / 2)
		case a && (free > 0 || start == 1):
			x += free
		case b && free > 0:
		default:
			x += justifySelf(n.selfJustified(p.Node), n.Style.RTL, p.Style.RTL, free)
		}
		p.set(pair{x, at}, p.size)
		p.shift(inner, n.Style.RTL)
	}
	return out
}

func blockShift(w string, free float64) float64 {
	safe, w := safely(w)
	if free < 0 && (safe != "" || w == "space-around" || w == "space-evenly") {
		return 0
	}
	switch w {
	case "end", "flex-end":
		return free
	case "center", "space-around", "space-evenly":
		return unit(free / 2)
	}
	return 0
}

func (n *Node) selfJustified(c *Node) string {
	if w := c.Style.JustifySelf; w != "" && w != "auto" {
		return w
	}
	return n.Style.JustifyItems
}

// justifySelf gives the place of a box in the free room of its row, from the left.
func justifySelf(w string, rtl, own bool, free float64) float64 {
	safe, w := safely(w)
	left := !rtl
	switch w {
	case "center":
		if safe == "" || free > 0 {
			return unit(free / 2)
		}
	case "end", "flex-end":
		if safe == "" || free > 0 {
			left = rtl
		}
	case "self-start":
		left = !own
	case "self-end":
		left = own
	case "left":
		left = true
	case "right":
		left = false
	}
	if left {
		return 0
	}
	return free
}

// contentWidth gives the width that the children want in the room of the box.
func (n *Node) contentWidth(in input, f *frame) float64 {
	room := in.room[X]
	if definite(room) {
		room = math.Max(0, atMost(room, f.max[X])-f.inset[X])
	}
	widest := 0.0
	for _, c := range n.Children {
		if !flows(c) {
			continue
		}
		want := input{known: pair{unknown, unknown}, parent: pair{unknown, unknown}, room: pair{room, maxContent}}
		if known(in.known[Y]) && !in.loose[Y] {
			want.parent[Y] = in.known[Y] - f.inset[Y]
		}
		margin := box(c, want.parent, want.room).margin.sum()[X]
		if definite(room) {
			want.room[X] = math.Max(0, room-margin)
		}
		widest = math.Max(widest, c.compute(want).size[X]+margin)
	}
	return widest + f.inset[X]
}

func (n *Node) outOfFlow(f *frame, size pair, c *Node, y float64, start int) {
	area := pair{}
	for a := range area {
		area[a] = size[a] - f.border.sum()[a] - f.gutter.sum()[a]
	}
	flip := [2]bool{n.Style.RTL, false}
	border, gutter, padding := f.border.flip(flip), f.gutter.flip(flip), f.padding.flip(flip)
	c.absolute(area, [2][2]float64{{0, area[X]}, {0, area[Y]}}, flip, n.Style.RTL, n.scrolls(), func(a int) (float64, string) {
		if a == Y {
			return y - border[Y][0] - gutter[Y][0], "start"
		}
		return padding[X][0], "start"
	}, func(a int, at, length float64) float64 {
		at += border[a][0] + gutter[a][0]
		if flip[a] {
			return size[a] - at - length
		}
		return at
	})
}
