package layout

import (
	"math"
)

// Node is one box. Compute fills X, Y (from the border box of the parent), Width and Height.
type Node struct {
	Style    Style
	Children []*Node
	// Measure gives the size of the content of a node without children, such as text, for a width. The width is infinite when the
	// content may take all that it wants, and 0 when it must be as narrow as it can.
	Measure             func(width float64) (w, h, baseline float64)
	X, Y, Width, Height float64

	known []answer // what was computed since the last change
	text  *Node    // the box around the own text, when that is an item
}

// Scrollbar is the width that a scrolling axis takes from its box.
const Scrollbar = 15

type input struct {
	known, parent, room pair
	loose               [2]bool // known, but no base for the percentages of the children
	again               bool    // the content has given the height and gives it anew: it breaks no columns
	collapse            bool    // the parent stacks blocks: margins collapse with those of the children
	content             bool    // the sizes of the style do not count: the parent asks for the content
	baseline            bool    // the first baseline counts, not only the size
	final               bool    // the children get their places too
	exact               bool    // space.go has found the sizes: known is what the box has, and seen the height for the children
	natural             bool    // the height of the content is asked, whatever height is known
	seen                float64
	extent              float64 // the height at which a column breaks, unknown without one
}

// answer is an output with the input that gave it. A node gets few different inputs, so a list is faster than a map.
type answer struct {
	in  input
	out output
}

type output struct {
	size         pair
	baseline     float64 // from the top of the border box to the first line; NaN without one
	above, below strut   // the margins of the children that collapse through the edges of the box
	through      bool    // the box has no height, so all its margins are one
}

func (l Length) of(base float64) float64 {
	switch l.Unit {
	case Px:
		return unit(l.Value)
	case Percent:
		return unit(l.Value * base)
	}
	return unknown
}

// resolve gives the edges in px; a percentage is one of the width, in both axes.
func (e Edges) resolve(width float64) (out edges) {
	out = e.lengths(pair{width, width})
	for a := range out {
		out[a] = [2]float64{orZero(out[a][0]), orZero(out[a][1])}
	}
	return out
}

// lengths gives the edges as they are, unknown where the style gives none.
func (e Edges) lengths(base pair) (out edges) {
	for a := range e {
		out[a] = [2]float64{e[a][0].of(base[a]), e[a][1].of(base[a])}
	}
	return out
}

// autos says which margins are automatic.
func autos(e Edges) (out [2][2]bool) {
	for a := range e {
		out[a] = [2]bool{e[a][0].Unit == Auto, e[a][1].Unit == Auto}
	}
	return out
}

// Compute lays out a tree in a room of the given size; an infinite size leaves the axis to the content.
func Compute(root *Node, width, height float64) {
	room := pair{width, height}
	parent := room
	for a := range parent {
		if !definite(parent[a]) {
			parent[a] = unknown
		}
	}
	root.forget()
	f := plain(root, parent)
	s := space{room: parent, percent: parent}
	if root.Style.Position != "absolute" && root.Style.Display != "inline-block" {
		s.auto[X] = fillsRoom
	} else {
		s.room[X], s.fixed[X] = root.widthOutOfFlow(&f, s), true
	}
	_, out := root.lay(&f, s, input{final: true})
	root.Width, root.Height = out.size[X], out.size[Y]
	root.X, root.Y = f.margin[X][0], f.margin[Y][0]
}

func (n *Node) forget() {
	n.known = n.known[:0]
	if n.text != nil {
		n.text.forget()
	}
	for _, c := range n.Children {
		c.forget()
	}
}

// frame holds the sizes of one node, all of the border box.
type frame struct {
	size, min, max          pair
	margin, padding, border edges
	gutter                  edges // the room of the scrollbars
	inset                   pair  // padding, border and gutter of both sides
	edge                    pair  // padding and border of both sides
	exact                   bool  // the sizes are found already
}

// limit holds a size between the limits, and never below the padding and the border.
func (f *frame) limit(axis int, size float64) float64 {
	return atLeast(clamp(size, f.min[axis], f.max[axis]), f.edge[axis])
}

// box gives the frame with the sizes that the content or the room decides.
func box(n *Node, parent, room pair) frame {
	f := plain(n, parent)
	n.words(&f, parent, room)
	n.transfer(&f)
	return f
}

func plain(n *Node, parent pair) (f frame) {
	s := &n.Style
	f.margin, f.padding, f.border = s.Margin.resolve(parent[X]), s.Padding.resolve(parent[X]), s.Border.resolve(parent[X])
	if s.Overflow[Y] == "scroll" {
		side := 1
		if s.RTL {
			side = 0
		}
		f.gutter[X][side] = Scrollbar
	}
	if s.Overflow[X] == "scroll" {
		f.gutter[Y][1] = Scrollbar
	}
	p, b, g := f.padding.sum(), f.border.sum(), f.gutter.sum()
	for a := range f.edge {
		f.edge[a] = p[a] + b[a]
		f.inset[a] = f.edge[a] + g[a]
	}
	sizes := func(l [2]Length) (out pair) {
		for a := range l {
			out[a] = l[a].of(parent[a])
			if s.ContentBox {
				out[a] += f.edge[a]
			}
			out[a] = atLeast(out[a], f.edge[a])
		}
		return out
	}
	f.size, f.min, f.max = sizes(s.Size), sizes(s.Min), sizes(s.Max)
	return f
}

// transfer brings the limits of one axis to the other when the ratio decides both sizes.
func (n *Node) transfer(f *frame) {
	if n.Style.Ratio == 0 || known(f.size[X]) || known(f.size[Y]) {
		return
	}
	low, high := f.min, f.max
	for a := range low {
		if most := n.ratio(f, 1-a, high[1-a]); known(most) {
			f.max[a] = atLeast(atMost(most, high[a]), low[a])
		}
		if least := n.ratio(f, 1-a, low[1-a]); known(least) {
			f.min[a] = atLeast(atMost(least, high[a]), low[a])
		}
	}
}

// words resolves the sizes that the content or the room decides.
func (n *Node) words(f *frame, parent, room pair) {
	margin := f.margin.sum()
	for a := range room {
		for k, l := range []Length{n.Style.Size[a], n.Style.Min[a], n.Style.Max[a]} {
			if l.Unit < MinContent || l.Unit > Stretch {
				continue
			}
			to := []*float64{&f.size[a], &f.min[a], &f.max[a]}[k]
			*to = n.word(l.Unit, a, roomOr(room[a], parent[a])-margin[a])
		}
	}
}

func roomOr(room, parent float64) float64 {
	if definite(room) && known(room) || !known(parent) {
		return room
	}
	return parent
}

func (n *Node) word(u Unit, axis int, room float64) float64 {
	if u == Stretch {
		if definite(room) {
			return math.Max(0, room)
		}
		return unknown
	}
	if axis == Y {
		return unknown // the height of the content is the automatic one
	}
	measure := func(width float64) float64 {
		return n.compute(input{known: pair{unknown, unknown}, parent: pair{unknown, unknown}, room: pair{width, maxContent}, content: true}).size[X]
	}
	switch u {
	case MinContent:
		return measure(minContent)
	case FitContent:
		if !definite(room) {
			return measure(room)
		}
		return math.Min(measure(maxContent), math.Max(measure(minContent), room))
	}
	return measure(maxContent)
}

// base gives the content box as the base of percentages.
func (n *Node) base(f *frame, in input, size pair) (out pair) {
	for a := range out {
		out[a] = math.Max(0, size[a]-f.inset[a])
	}
	if in.exact {
		out[Y] = positive(in.seen - f.inset[Y])
		return out
	}
	// A height that the content gave is none to take a percentage of.
	if (in.loose[Y] || !known(f.size[Y]) && !known(in.known[Y])) && n.Style.Ratio == 0 {
		out[Y] = unknown
	}
	return out
}

// ratio gives the size of one axis from the one of the other.
func (n *Node) ratio(f *frame, from int, size float64) float64 {
	r := n.Style.Ratio
	if r == 0 || !known(size) {
		return unknown
	}
	edge := pair{}
	if n.Style.ContentBox {
		edge = f.edge
	}
	size -= edge[from]
	if from == X {
		return atLeast(unit(size/r)+edge[Y], f.edge[Y])
	}
	return atLeast(unit(size*r)+edge[X], f.edge[X])
}

func (n *Node) fill(f *frame, size pair) pair {
	if f.exact {
		return size
	}
	if known(size[X]) && !known(size[Y]) {
		size[Y] = n.ratio(f, X, size[X])
	} else if known(size[Y]) && !known(size[X]) {
		size[X] = n.ratio(f, Y, size[Y])
	}
	return size
}

// key makes an input comparable: NaN is not equal to itself.
func (in input) key() input {
	in.seen, in.extent = or(in.seen, -math.MaxFloat64), or(in.extent, -math.MaxFloat64)
	for _, p := range []*pair{&in.known, &in.parent, &in.room} {
		for a := range p {
			if !known(p[a]) {
				p[a] = -math.MaxFloat64
			}
		}
	}
	return in
}

func (n *Node) compute(in input) output {
	key := in.key()
	for i := range n.known {
		if !in.final && n.known[i].in == key {
			return n.known[i].out
		}
	}
	var out output
	switch {
	case n.Style.Display == "none":
		n.hide()
		out.baseline = unknown
	case len(n.Children) == 0 && (n.Measure != nil && !n.contains() || n.Measure == nil && !n.Style.grids() && !(in.collapse && n.stacks())):
		out = n.leaf(in)
	case n.Style.flexes():
		out = n.flex(in)
	case n.Style.grids():
		out = n.grid(in)
	default:
		out = n.block(in)
	}
	if known(out.baseline) && n.hides() {
		out.baseline = positive(math.Min(out.baseline, out.size[Y])) // a line that is cut off counts at the edge
	}
	if !in.final {
		n.known = append(n.known, answer{key, out})
	}
	return out
}

// contains says whether the box lays out its children as items, and not as blocks.
func (n *Node) contains() bool {
	switch n.Style.Display {
	case "flex", "inline-flex", "grid", "inline-grid":
		return true
	}
	return false
}

func cuts(overflow string) bool {
	return overflow == "hidden" || overflow == "scroll" || overflow == "auto"
}

// flows says whether a box takes room in its parent.
func flows(n *Node) bool {
	return n.Style.Display != "none" && n.Style.Position != "absolute" && n.Style.Position != "fixed"
}

func (s *Style) flexes() bool { return s.Display == "flex" || s.Display == "inline-flex" }
func (s *Style) grids() bool  { return s.Display == "grid" || s.Display == "inline-grid" }

// hides says whether what leaves the box is cut or scrolls.
func (n *Node) hides() bool { return cuts(n.Style.Overflow[X]) || cuts(n.Style.Overflow[Y]) }

func (n *Node) set(at, size pair) { n.X, n.Y, n.Width, n.Height = at[X], at[Y], size[X], size[Y] }

// shift moves a relative box by its insets.
func (n *Node) shift(parent pair, rtl bool) {
	if n.Style.Position != "relative" {
		return
	}
	inset := n.Style.Inset.lengths(parent)
	if rtl && known(inset[X][1]) {
		inset[X][0] = unknown // the start of the writing counts when both are given
	}
	n.X += or(inset[X][0], -orZero(inset[X][1]))
	n.Y += or(inset[Y][0], -orZero(inset[Y][1]))
}

func (n *Node) hide() {
	n.X, n.Y, n.Width, n.Height = 0, 0, 0, 0
	for _, c := range n.Children {
		c.hide()
	}
}

// outer gives the known sizes of a node from its style and its parent, and its limits.
func (n *Node) outer(in input) (f frame, size pair) {
	if in.exact {
		f = plain(n, in.parent)
		f.size, f.exact = in.known, true
		if in.content || in.natural {
			f.min, f.max = pair{unknown, unknown}, pair{unknown, unknown}
		}
		return f, in.known
	}
	if in.content {
		f = plain(n, in.parent)
		f.size, f.min, f.max = pair{unknown, unknown}, pair{unknown, unknown}, pair{unknown, unknown}
		size = n.fill(&f, in.known)
		return f, size
	}
	f = box(n, in.parent, in.room)
	own := n.fill(&f, f.size)
	for a := range size {
		size[a] = in.known[a]
		if !known(size[a]) {
			size[a] = clamp(own[a], f.min[a], f.max[a])
		}
		if !known(size[a]) && known(f.min[a]) && known(f.max[a]) && f.max[a] <= f.min[a] {
			size[a] = f.min[a]
		}
		if known(size[a]) {
			size[a] = atLeast(size[a], f.edge[a])
		}
	}
	return f, size
}

// items gives the children of a flex or a grid box. Its own text is one item without a style, as browsers have it.
func (n *Node) items() []*Node {
	if n.Measure == nil {
		return n.Children
	}
	if n.text == nil {
		n.text = &Node{Style: Initial()}
	}
	n.text.Style.RTL, n.text.Measure = n.Style.RTL, n.Measure
	return []*Node{n.text}
}

// leaf gives the size of a box without children: the one of its text, or of its padding and border.
func (n *Node) leaf(in input) output {
	f, size := n.outer(in)
	size = n.fill(&f, size)
	tied := !in.exact && n.Style.Ratio > 0 && !known(in.known[Y]) && !known(f.size[Y]) // the ratio gives the height
	if n.Measure != nil {
		return n.measured(in, &f, size, tied)
	}
	for a := range size {
		if !known(size[a]) {
			size[a] = f.limit(a, f.inset[a])
		}
	}
	if in.natural {
		size[Y] = f.inset[Y]
	}
	if tied {
		size[Y] = clamp(n.ratio(&f, X, size[X]), f.min[Y], f.max[Y])
	}
	return output{size: size, baseline: unknown}
}

func (n *Node) measured(in input, f *frame, size pair, tied bool) output {
	if !known(size[X]) {
		// Text that breaks is as wide as its room, and not as its longest line; but never narrower than its longest word.
		size[X] = f.limit(X, f.inset[X]+fit(in.room[X]-f.inset[X], func(room float64) float64 {
			if room == minContent {
				room = 0
			}
			width, _, _ := n.Measure(room)
			return width
		}))
	}
	_, h, first := n.Measure(positive(size[X] - f.inset[X]))
	content := h + f.inset[Y]
	switch {
	case in.natural:
		size[Y] = content
	case tied && cuts(n.Style.Overflow[Y]):
		size[Y] = clamp(n.ratio(f, X, size[X]), f.min[Y], f.max[Y])
	case tied: // a box is never lower than its text, unless its own limits say so
		own := plain(n, in.parent)
		size[Y] = clamp(math.Max(clamp(n.ratio(f, X, size[X]), f.min[Y], f.max[Y]), content), own.min[Y], own.max[Y])
	case !known(size[Y]):
		size[Y] = f.limit(Y, content)
	}
	shift := direction{vertical: true}.resolve(n.Style.AlignContent).offset(size[Y]-content, false)
	return output{size: size, baseline: first + f.border[Y][0] + f.padding[Y][0] + shift}
}
