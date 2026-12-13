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
	return n.Style.Display == "block" && !n.hides() && (n.Style.AlignContent == "" || n.Style.AlignContent == "normal")
}

// stacked is a child with its place from the top of the content box.
type stacked struct {
	*Node
	frame
	y  float64
	in input // with the sizes that the box has
}

// stacker puts the children of a block below each other.
type stacker struct {
	*Node
	in          input
	frame       // of the block
	inner, room pair
	top, bottom float64 // what stands between the edge of the box and the content
	collapse    bool    // the margins of the block may join those of its children
	above       bool    // so far all margins leave through the top
	y           float64
	pending     strut // the margins below the last box
	boxes       []stacked
	out         output
}

// block stacks the children from the top, each as wide as the box.
func (n *Node) block(in input) output {
	b := &stacker{Node: n, in: in, out: output{baseline: unknown}}
	f, size := n.outer(in)
	b.frame, size = f, n.fill(&f, size)
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline && !in.collapse && !in.natural {
		return output{size: size, baseline: unknown}
	}
	if !known(size[X]) {
		size[X] = b.limit(X, b.contentWidth())
		size = n.fill(&f, size)
	}
	base := n.base(&f, in, size)
	b.inner = pair{positive(size[X] - f.inset[X]), base[Y]}
	b.room = pair{b.inner[X], or(base[Y], maxContent)}
	b.top = f.border[Y][0] + f.padding[Y][0] + f.gutter[Y][0]
	b.bottom = f.inset[Y] - b.top
	b.collapse = in.collapse && n.stacks()
	b.above = b.collapse && b.top == 0
	for _, c := range n.Children {
		b.stack(c)
	}
	b.close(size[Y])
	if in.natural {
		size[Y] = positive(b.y) + b.inset[Y]
	} else if !known(size[Y]) {
		size[Y] = b.limit(Y, b.y+b.inset[Y])
	}
	b.out.size = size
	if in.final {
		b.finish(size)
	}
	return b.out
}

// stack puts a child below the ones before.
func (b *stacker) stack(c *Node) {
	if c.Style.Display == "none" {
		if b.in.final {
			c.hide()
		}
		return
	}
	if !flows(c) {
		b.boxes = append(b.boxes, stacked{Node: c, y: b.below(b.pending)})
		return
	}
	f := plain(c, b.inner)
	in, got := c.lay(&f, b.offer(c), input{collapse: true, baseline: b.in.baseline || b.in.final})
	margins := b.pending.add(f.margin[Y][0]).join(got.above)
	if got.through {
		b.pending = margins.join(got.below).add(f.margin[Y][1])
		b.boxes = append(b.boxes, stacked{c, f, b.below(margins), in})
		return
	}
	b.y = b.below(margins)
	if b.above {
		b.out.above, b.above = margins, false
	}
	b.boxes = append(b.boxes, stacked{c, f, b.y, in})
	if !known(b.out.baseline) && known(got.baseline) {
		b.out.baseline = b.top + b.y + got.baseline
	}
	b.y += got.size[Y]
	b.pending = strut{}.add(f.margin[Y][1]).join(got.below)
}

// below gives the place after some margins, which take no room where they leave through the top.
func (b *stacker) below(margins strut) float64 {
	if b.above {
		return b.y
	}
	return b.y + margins.value()
}

// offer gives the space of a child: it is as wide as the block unless its style or its alignment says otherwise.
func (b *stacker) offer(c *Node) space {
	s := space{room: b.inner, percent: b.inner, auto: [2]way{fillsRoom, fitsContent}}
	s.leaves = [2]bool{b.collapse && b.top == 0, b.collapse && b.bottom == 0}
	if place := b.align(c).place; place == stretch {
		s.auto[X] = stretched
	} else if place != normal {
		s.auto[X] = fitsContent
	}
	return s
}

func (b *stacker) align(c *Node) alignment {
	return direction{rtl: b.Style.RTL, own: c.Style.RTL}.resolve(own(c.Style.JustifySelf, b.Style.JustifyItems))
}

// close decides where the last margins go: out through the top or the bottom, or into the height.
func (b *stacker) close(height float64) {
	firm := known(height) && known(b.in.known[Y]) || known(b.size[Y])
	least := orZero(b.min[Y])
	switch {
	case b.above && b.bottom == 0 && orZero(height) == 0 && least <= 0:
		b.out.through, b.out.above = true, b.pending
	case b.above:
		b.out.above = b.pending
	case !b.collapse || b.bottom > 0 || firm:
		b.y += b.pending.value()
	case least <= b.y+b.inset[Y] && !(b.max[Y] < b.y+b.inset[Y]): // else a limit stands between the margins
		b.out.below = b.pending
	}
}

// finish lays out what is inside of the children and sets their places.
func (b *stacker) finish(size pair) {
	shift := direction{vertical: true}.resolve(b.Style.AlignContent).offset(size[Y]-b.inset[Y]-b.y, false)
	back := [2]bool{b.Style.RTL, false}
	start := mirror(b.border, back)[X][0] + mirror(b.padding, back)[X][0] + mirror(b.gutter, back)[X][0]
	for _, c := range b.boxes {
		y := b.top + c.y + shift
		if !flows(c.Node) {
			b.outOfFlow(c.Node, size, y)
			continue
		}
		c.in.final, c.in.again = true, c.in.loose[Y]
		c.Node.compute(c.in)
		used := c.in.known
		free := b.inner[X] - used[X] - c.margin.sum()[X]
		x := start + mirror(c.margin, back)[X][0] + b.align(c.Node).within(free, mirror(autos(c.Style.Margin), back)[X], false)
		if b.Style.RTL {
			x = size[X] - x - used[X]
		}
		c.set(pair{x, y}, used)
		c.shift(b.inner, b.Style.RTL)
	}
}

func (b *stacker) outOfFlow(c *Node, size pair, y float64) {
	h := b.holder(&b.frame, size, [2]bool{})
	padding := mirror(b.padding, [2]bool{b.Style.RTL, false})
	h.static = func(a int) (float64, alignment) {
		if a == Y {
			return y - h.origin[Y], alignment{place: start}
		}
		return padding[X][0], alignment{place: start}
	}
	c.absolute(h)
}

// contentWidth gives the width that the children want in the room of the box.
func (b *stacker) contentWidth() float64 {
	s := space{room: pair{unknown, unknown}, percent: pair{unknown, unknown}}
	if !b.in.loose[Y] {
		s.percent[Y] = positive(b.in.known[Y] - b.inset[Y])
		s.room[Y] = s.percent[Y]
	}
	var widest span
	for _, c := range b.Children {
		if !flows(c) {
			continue
		}
		f := plain(c, s.percent)
		part, margin := c.contribution(&f, s), f.margin.sum()[X]
		widest = span{math.Max(widest.least, part.least+margin), math.Max(widest.most, part.most+margin)}
	}
	return b.inset[X] + fit(atMost(b.in.room[X], b.max[X])-b.inset[X], func(room float64) float64 {
		if room == minContent {
			return widest.least
		}
		return widest.most
	})
}
