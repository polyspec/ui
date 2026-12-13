package layout

import "math"

// A box out of the flow is laid out from the start of the writing of its parent, whatever the axes of the parent are. So the
// parent gives its own facts in these terms, and nothing here knows of a reversed axis.

// holder is what a parent gives to a box out of the flow.
type holder struct {
	area   pair  // the box that the insets count from
	limits edges // the start and the end of the padding box of the parent, seen from the area
	rtl    bool
	static func(axis int) (point float64, a alignment) // where the box stands without insets
	origin pair                                        // the start of the area, from the start of the border box of the parent
	whole  pair                                        // the size of that border box
}

// holder gives the facts that do not depend on the box. The edges of the frame are mirrored on the axes that run backwards.
func (n *Node) holder(f *frame, size pair, flip [2]bool) holder {
	h := holder{rtl: n.Style.RTL, whole: size}
	back := [2]bool{flip[X] != h.rtl, flip[Y]}
	border, gutter := mirror(f.border, back), mirror(f.gutter, back)
	for a := range size {
		h.area[a] = size[a] - border.sum()[a] - gutter.sum()[a]
		h.limits[a][1] = h.area[a]
		if n.hides() && back[a] {
			h.limits[a][0] = math.Inf(-1) // what scrolls has no end on the side where its content flows out
		} else if n.hides() {
			h.limits[a][1] = math.Inf(1)
		}
		h.origin[a] = border[a][0] + gutter[a][0]
	}
	return h
}

type outOfFlow struct {
	*Node
	holder
	frame
	auto  [2][2]bool
	inset edges
	self  [2]alignment
	outer pair // the used size with the margins
}

func (n *Node) absolute(h holder) {
	if n.Style.Display == "none" {
		n.hide()
		return
	}
	b := &outOfFlow{Node: n, holder: h}
	backwards := [2]bool{h.rtl, false}
	b.auto, b.inset = mirror(autos(n.Style.Margin), backwards), mirror(n.Style.Inset.lengths(h.area), backwards)
	for a, word := range []string{n.Style.JustifySelf, n.Style.AlignSelf} {
		b.self[a] = direction{vertical: a == Y, rtl: h.rtl, own: n.Style.RTL}.resolve(word)
	}
	room := b.room()
	b.frame = box(n, h.area, room)
	b.margin = mirror(b.margin, backwards)
	size := b.measure(room)
	at := pair{}
	for a := range at {
		b.outer[a] = size[a] + b.margin.sum()[a]
		at[a] = h.origin[a] + b.at(a) + b.margin[a][0]
		if backwards[a] {
			at[a] = h.whole[a] - at[a] - size[a]
		}
	}
	n.set(at, size)
}

// held says whether both insets of an axis are given.
func (b *outOfFlow) held(a int) bool { return known(b.inset[a][0]) && known(b.inset[a][1]) }

func (b *outOfFlow) room() (room pair) {
	for a := range room {
		room[a] = b.area[a] - orZero(b.inset[a][0]) - orZero(b.inset[a][1])
		if known(b.inset[a][0]) || known(b.inset[a][1]) {
			continue
		}
		// The room runs from the static point to the edge, or to both sides of it.
		switch point, word := b.static(a); word.place {
		case end:
			room[a] = point
		case center:
			room[a] = 2 * math.Min(point, b.area[a]-point)
		default:
			room[a] = b.area[a] - point
		}
	}
	return room
}

// measure gives the used size and lays out what is inside.
func (b *outOfFlow) measure(room pair) pair {
	for a := range b.size {
		if !known(b.size[a]) && b.held(a) && b.self[a].place == stretch {
			b.size[a] = positive(positive(room[a]) - b.margin.sum()[a])
		}
	}
	size := b.sized(&b.frame)
	for a := range size {
		size[a] = clamp(size[a], b.min[a], b.max[a])
	}
	for a := range size {
		ratio := a == Y && b.share() > 0 && known(size[X])
		if known(size[a]) || !b.held(a) || !b.self[a].fills() || ratio {
			continue
		}
		size[a] = clamp(positive(positive(room[a])-b.margin.sum()[a]), b.min[a], b.max[a])
		size = b.fill(&b.frame, size)
	}
	for a := range size {
		size[a] = b.limit(a, size[a])
	}
	firm, filled := known(b.size[Y]), b.held(Y) && b.self[Y].fills()
	if known(b.size[X]) && (firm || filled) && (!b.held(X) || !b.self[X].fills() || b.self[X].place == normal && (firm || b.self[Y].place == stretch)) {
		size[X] = b.Node.held(&b.frame, size)
	}
	if !firm && filled && b.self[Y].place == normal && b.share() > 0 {
		size[Y] = b.fill(&b.frame, pair{size[X], unknown})[Y] // the room gives the width, and the width gives the height
	}
	in := input{known: size, parent: b.area}
	for a := range in.room {
		in.room[a] = positive(room[a] - b.margin.sum()[a])
	}
	in.loose[Y] = !known(size[Y]) || b.share() > 0 && !firm
	in.again = in.loose[Y]
	if !known(size[X]) || !known(size[Y]) {
		ask := in
		ask.loose[Y] = false
		got := b.Node.compute(ask).size
		for a := range size {
			if !known(size[a]) {
				size[a] = b.limit(a, got[a])
			}
		}
	}
	in.known, in.final = size, true
	b.Node.compute(in)
	return size
}

// at gives the place of the margin box from the start of the area.
func (b *outOfFlow) at(a int) float64 {
	first, second := b.inset[a][0], b.inset[a][1]
	switch {
	case b.held(a):
		return b.between(a)
	case known(first):
		return first
	case known(second):
		return b.area[a] - second - b.outer[a]
	}
	point, word := b.static(a)
	switch word.place {
	case end:
		point -= b.outer[a]
	case center:
		half := math.Min(point, b.area[a]-point)
		point += unit(half-b.outer[a]/2) - half
	}
	if word.overflow == safe {
		return positive(point)
	}
	return point
}

// between places a box that both insets hold.
func (b *outOfFlow) between(a int) float64 {
	low, high := b.inset[a][0], b.area[a]-b.inset[a][1]
	free := positive(high-low) - b.outer[a]
	auto, self := b.auto[a], b.self[a]
	switch {
	case auto[0] && !auto[1]:
		return low + free // this margin may be negative
	case auto[0] || auto[1]:
		return low + self.within(free, auto, false)
	}
	at := low + self.offset(free, false)
	if free >= 0 || self.place == normal || self.overflow == unsafe {
		return at
	}
	// What is aligned and does not fit moves into the box of the parent, as far as it can.
	// Of one in the middle, rounding has cut both sides.
	end := math.Max(low, high) + at - low - free
	if self.place == center {
		end = math.Max(low, high) - unit(free/2)
	}
	at -= positive(end - math.Max(b.limits[a][1], math.Max(low, high)))
	return math.Max(at, math.Min(b.limits[a][0], low))
}
