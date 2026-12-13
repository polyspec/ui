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
	raw   bool     // the content alone is asked, without the ratio
}

// Scrollbar is the width that a scrolling axis takes from its box.
const Scrollbar = 15

type input struct {
	known, parent, room pair
	loose               [2]bool // known, but no base for the percentages of the children
	again               bool    // the content has given the height and gives it anew: it breaks no columns
	collapse            bool    // the parent stacks blocks: margins collapse with those of the children
	raw                 bool    // the content is asked without the ratio; with both sizes given, for the height that it takes in them
	content             bool    // the sizes of the style do not count: the parent asks for the content
	baseline            bool    // the first baseline counts, not only the size
	final               bool    // the children get their places too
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
	b := box(root, parent, room)
	in := input{known: pair{unknown, unknown}, parent: parent, room: room, final: true}
	if !known(b.size[X]) && definite(width) && root.Style.Position != "absolute" && root.Style.Display != "inline-block" {
		in.known[X] = clamp(width-b.margin.sum()[X], b.min[X], b.max[X])
	}
	for a := range room {
		in.room[a] -= b.margin.sum()[a]
	}
	if root.Style.Position == "absolute" && known(b.size[X]) && known(b.size[Y]) {
		for a := range b.size {
			in.known[a] = b.limit(a, b.size[a])
		}
		in.known[X] = root.held(&b, in.known)
	}
	out := root.compute(in)
	root.Width, root.Height = out.size[X], out.size[Y]
	root.X, root.Y = b.margin[X][0], b.margin[Y][0]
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
	parent                  pair  // what the percentages were taken of
	flows                   bool  // the margins may join those of the block around
	own                     pair  // the largest size that the style gives
	free                    bool  // the parent asks for the content alone, so percentages of the height have no base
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
	f.parent = parent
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
	f.own = f.max
	return f
}

// transfer brings the limits of the height to a width that the style leaves open, where the box has a ratio.
func (n *Node) transfer(f *frame) {
	if n.share() > 0 && !known(f.size[X]) {
		n.carry(f, Y, pair{f.min[Y], f.max[Y]})
	}
}

// carry gives an axis the limits of the other one, as far as its own allow them. The padding and the border limit the box too.
func (n *Node) carry(f *frame, from int, limits pair) {
	to := 1 - from
	least, most := unknown, n.ratio(f, from, limits[1])
	if low := or(limits[0], f.edge[from]); low > 0 {
		least = n.ratio(f, from, low)
	}
	low := f.min[to]
	if known(least) {
		f.min[to] = atLeast(atMost(least, f.max[to]), low)
	}
	if known(most) {
		f.max[to] = atLeast(atMost(most, f.max[to]), f.min[to])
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
	// A height that the content gave is none to take a percentage of, but the one that the ratio gives is.
	if in.loose[Y] || !known(f.size[Y]) && !known(in.known[Y]) {
		out[Y] = unknown
		if height := n.ratio(f, X, size[X]); known(height) && n.share() > 0 {
			out[Y] = positive(f.limit(Y, height) - f.inset[Y])
		}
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

// share gives the ratio of width and height, or 0 without one and while the content alone is asked.
func (n *Node) share() float64 {
	if n.raw {
		return 0
	}
	return n.Style.Ratio
}

// sized gives the sizes of the style inside of their limits, with the one that the ratio adds.
func (n *Node) sized(f *frame) pair {
	size := f.size
	for a := range size {
		if known(size[a]) {
			size[a] = f.limit(a, size[a])
		}
	}
	return n.fill(f, size)
}

// fill gives the size that the ratio adds to the known one. It is never less than the content needs, where the style says nothing
// about a least size and what leaves the box is seen.
func (n *Node) fill(f *frame, size pair) pair {
	if n.share() == 0 || known(size[X]) == known(size[Y]) {
		return size
	}
	from := X
	if known(size[Y]) {
		from = Y
	}
	to := 1 - from
	if u := n.Style.Size[to].Unit; n.hides() || n.Style.Min[to].Unit > Auto || to == Y && !f.free && (u == Percent || u == Stretch) {
		size[to] = f.limit(to, n.ratio(f, from, size[from]))
		return size
	}
	in := input{known: size, parent: f.parent, room: pair{minContent, maxContent}, content: true, raw: true, collapse: f.flows}
	if to == Y && !f.free {
		in.known[Y] = f.limit(Y, n.ratio(f, X, size[X])) // what is inside sees this height
	}
	least := atMost(n.compute(in).size[to], f.own[to])
	size[to] = atLeast(f.limit(to, n.ratio(f, from, size[from])), least)
	f.max[to] = atLeast(f.max[to], least)
	return size
}

// held gives a box out of the flow, whose height is given, no less than the width of its content, also where the style gives one.
func (n *Node) held(f *frame, size pair) float64 {
	if n.share() == 0 || n.hides() || n.Style.Min[X].Unit > Auto || !known(size[X]) || !known(size[Y]) {
		return size[X]
	}
	in := input{known: pair{unknown, size[Y]}, parent: f.parent, room: pair{minContent, maxContent}, content: true, raw: true}
	return atLeast(size[X], atMost(n.compute(in).size[X], f.own[X]))
}

// natural says whether the height is asked that the content takes in a box of the given sizes.
func (in input) natural() bool { return in.raw && known(in.known[X]) && known(in.known[Y]) }

// key makes an input comparable: NaN is not equal to itself.
func (in input) key() input {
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
	before := n.raw
	n.raw = in.raw
	defer func() { n.raw = before }()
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
	if in.content {
		f = plain(n, in.parent)
		low, high := f.min, f.max
		f.size, f.min, f.max, f.own = pair{unknown, unknown}, pair{unknown, unknown}, pair{unknown, unknown}, pair{unknown, unknown}
		if n.share() > 0 {
			for a := range low {
				if a == X || !known(in.known[Y]) {
					n.carry(&f, a, pair{low[a], high[a]})
				}
			}
			f.own, f.free = f.max, true
		}
		size = n.fill(&f, in.known)
		return f, size
	}
	f = box(n, in.parent, in.room)
	f.flows = in.collapse
	own := n.sized(&f)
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
	if n.Measure != nil {
		return n.measured(in, &f, size)
	}
	for a := range size {
		if !known(size[a]) {
			size[a] = f.limit(a, f.inset[a])
			size = n.fill(&f, size)
		}
	}
	if in.natural() {
		size[Y] = f.inset[Y]
	}
	return output{size: size, baseline: unknown}
}

func (n *Node) measured(in input, f *frame, size pair) output {
	if !known(size[X]) {
		// Text that breaks is as wide as its room, and not as its longest line; but never narrower than its longest word.
		size[X] = f.limit(X, f.inset[X]+fit(in.room[X]-f.inset[X], func(room float64) float64 {
			if room == minContent {
				room = 0
			}
			width, _, _ := n.Measure(room)
			return width
		}))
		size = n.fill(f, size)
	}
	_, h, first := n.Measure(positive(size[X] - f.inset[X]))
	content := h + f.inset[Y]
	if in.natural() {
		size[Y] = content
	} else if !known(size[Y]) {
		size[Y] = f.limit(Y, content)
	}
	shift := direction{vertical: true}.resolve(n.Style.AlignContent).offset(size[Y]-content, false)
	return output{size: size, baseline: first + f.border[Y][0] + f.padding[Y][0] + shift}
}
