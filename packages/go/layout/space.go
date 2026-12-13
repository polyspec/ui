package layout

import (
	"math"
	"slices"
)

// The size of every box is found here, as Blink does it in length_utils.cc and block_node.cc. A parent describes the space that it
// has for a child and never looks at the ratio, the limits or the content of the child. Each function names the one it follows.

// way says how an automatic size behaves in its space.
type way uint8

const (
	fitsContent way = iota
	fillsRoom       // as a block does, unless the ratio gives the size
	stretched       // the alignment asks for it, also against the ratio
)

// space is what a parent offers: ConstraintSpace.
type space struct {
	room, percent pair // with the margins of the child; unknown where the content decides
	auto          [2]way
	fixed         [2]bool // the room is the size of the box itself
	leaves        [2]bool // the margins above and below that go out of the parent, and so take nothing from its height
	open          bool    // the height is not known before the content: IsInitialBlockSizeIndefinite
}

// taken gives what is left of the height of the room for a box that stretches.
func (s *space) taken(f *frame) float64 {
	room := s.room[Y]
	for side, leaves := range s.leaves {
		if !leaves {
			room -= f.margin[Y][side]
		}
	}
	return atLeast(positive(room), f.edge[Y])
}

// What a length is resolved for decides what a part of an unknown size means.
type role uint8

const (
	asSize role = iota
	asLeast
	asMost
)

// span holds the least width that a content needs, and the most that it wants.
type span struct{ least, most float64 }

// widths gives the widths that the content wants. What is asked is either the content alone, or the content as the ratio sees it.
type widths func(alone bool) span

func isContent(u Unit) bool { return u >= MinContent && u < Stretch }

// width is ComputeInlineSizeForFragment.
func (n *Node) width(f *frame, s space) float64 {
	if s.fixed[X] {
		return s.room[X]
	}
	word := &n.Style.Size
	shared := n.Style.Ratio > 0 && (word[Y].Unit > Auto || s.auto[Y] == stretched) && known(n.height(f, s, unknown, unknown))
	auto := FitContent
	switch {
	case !known(s.room[X]):
		auto = MinContent
	case s.auto[X] == stretched || s.auto[X] == fillsRoom && !shared:
		auto = Stretch
	}
	used := word[X].Unit
	if used <= Auto {
		used = auto
	}
	ask := func(alone bool) span { return n.wants(f, s, alone) }
	size := n.across(f, s, Length{Value: word[X].Value, Unit: used}, asSize, ask)
	least, most := n.widthLimits(f, s, shared && isContent(used) && !cuts(n.Style.Overflow[X]), true, ask)
	return clamp(size, least, most)
}

// across is ResolveInlineLengthInternal.
func (n *Node) across(f *frame, s space, l Length, as role, ask widths) float64 {
	room := positive(s.room[X] - f.margin.sum()[X])
	switch l.Unit {
	case Unset, Auto:
		if as == asLeast {
			return f.edge[X]
		}
		return unknown
	case Stretch:
		return atLeast(room, f.edge[X])
	case MinContent:
		return ask(false).least
	case MaxContent:
		return ask(false).most
	case FitContent:
		if want := ask(false); known(room) {
			return math.Max(want.least, math.Min(want.most, room))
		} else if as == asLeast {
			return want.least
		} else if as == asMost {
			return want.most
		}
		return unknown
	}
	return n.boxed(f, l, X, s.percent[X], as)
}

// boxed gives the border box of a length in px or of a part.
func (n *Node) boxed(f *frame, l Length, axis int, base float64, as role) float64 {
	if l.Unit == Percent && !known(base) && as == asLeast {
		base = 0
	}
	size := l.of(base)
	if n.Style.ContentBox {
		size += f.edge[axis]
	}
	return atLeast(size, f.edge[axis])
}

// widthLimits is ComputeMinMaxInlineSizes. With held, an automatic least width is the one of the content; with carried, the limits
// of the height count through the ratio.
func (n *Node) widthLimits(f *frame, s space, held, carried bool, ask widths) (least, most float64) {
	low, high := n.Style.Min[X], n.Style.Max[X]
	least, most = n.across(f, s, low, asLeast, ask), n.across(f, s, high, asMost, ask)
	if held && low.Unit <= Auto {
		least = atMost(ask(true).least, most)
	}
	if carried && n.Style.Ratio > 0 && n.Style.Size[X].Unit <= Auto && s.auto[X] != stretched {
		from, to := n.carriedWidth(f, s)
		least, most = math.Max(least, atMost(from, most)), atMost(or(most, to), to)
	}
	return least, atLeast(most, least)
}

// carriedWidth is ComputeMinMaxInlineSizesFromAspectRatio.
func (n *Node) carriedWidth(f *frame, s space) (least, most float64) {
	low, high := n.heightLimits(f, s, false, unknown)
	return n.carried(f, Y, low, high)
}

// carried is ComputeTransferredMinMax…Sizes: the limits of one axis seen through the ratio.
func (n *Node) carried(f *frame, from int, low, high float64) (least, most float64) {
	if low > 0 {
		least = n.ratio(f, from, low)
	}
	most = n.ratio(f, from, high)
	if most < least {
		most = least
	}
	return least, most
}

// heightLimits is ComputeMinMaxBlockSizes. With held, an automatic least height is the one of the content.
func (n *Node) heightLimits(f *frame, s space, held bool, content float64) (least, most float64) {
	limit := func(l Length, as role) float64 {
		switch {
		case l.Unit <= Auto && as == asLeast:
			return f.edge[Y]
		case l.Unit <= Auto:
			return unknown
		case l.Unit == Stretch:
			return s.taken(f)
		case isContent(l.Unit):
			return content
		}
		return n.boxed(f, l, Y, s.percent[Y], as)
	}
	least, most = limit(n.Style.Min[Y], asLeast), limit(n.Style.Max[Y], asMost)
	if held && n.Style.Min[Y].Unit <= Auto {
		least = atMost(content, most)
	}
	return least, atLeast(most, least)
}

// height is ComputeBlockSizeForFragment. The content is unknown before the layout, and the width while the width itself is asked.
func (n *Node) height(f *frame, s space, content, width float64) float64 {
	if s.fixed[Y] {
		return s.room[Y]
	}
	shared := n.Style.Ratio > 0 && known(width)
	word := n.Style.Size[Y]
	used := word.Unit
	if used <= Auto {
		used = FitContent
		if known(s.room[Y]) && (s.auto[Y] == stretched || s.auto[Y] == fillsRoom && !shared) {
			used = Stretch
		}
	}
	natural := content
	if shared {
		natural = n.ratio(f, X, width)
	}
	size := natural
	switch {
	case used == Stretch:
		size = or(s.taken(f), natural)
	case !isContent(used):
		size = or(n.boxed(f, word, Y, s.percent[Y], asSize), natural)
	}
	if !known(size) {
		return unknown
	}
	least, most := n.heightLimits(f, s, shared && known(content) && isContent(used) && !cuts(n.Style.Overflow[Y]), content)
	return clamp(size, least, most)
}

// before is ComputeInitialBlockSizeForFragment: the height that the content sees.
func (n *Node) before(f *frame, s space, width float64) float64 {
	if s.open {
		return unknown
	}
	return n.height(f, s, unknown, width)
}

// wants is BlockNode::ComputeMinMaxSizes: the widths of the content, which follow from the height where the box has a ratio.
func (n *Node) wants(f *frame, s space, alone bool) span {
	height := n.before(f, s, unknown)
	if n.Style.Ratio > 0 && !alone && known(height) {
		width := n.ratio(f, Y, height)
		return span{width, width}
	}
	out := n.contentWidths(f, s, height)
	if n.Style.Ratio > 0 && !known(height) {
		least, most := n.carriedWidth(f, s)
		out = span{clamp(out.least, least, most), clamp(out.most, least, most)}
	}
	return out
}

// contribution is ComputeMinAndMaxContentContribution: the part of a child in the width of its parent.
func (n *Node) contribution(f *frame, s space) span {
	followed := false
	ask := func(alone bool) span {
		followed = followed || !alone && n.Style.Ratio > 0 && known(n.before(f, s, unknown))
		return n.wants(f, s, alone)
	}
	word := n.Style.Size[X]
	if word.Unit <= Auto {
		word.Unit = FitContent
	}
	size := n.across(f, s, word, asSize, ask)
	out := span{size, size}
	if !known(size) {
		out = ask(false)
	}
	least, most := n.widthLimits(f, s, followed && !cuts(n.Style.Overflow[X]), true, ask)
	return span{clamp(out.least, least, most), clamp(out.most, least, most)}
}

// contentWidths asks the layout of the content for its widths, with the height that it sees. As in browsers, a box whose widths do not
// follow from its height keeps the first answer, even when another height would give a grid another number of rows.
func (n *Node) contentWidths(f *frame, s space, height float64) span {
	if w := &n.widths; n.keepsWidths() {
		if !w.asked {
			w.span = n.askWidths(f, s, height)
			w.asked, w.follows = true, n.follows()
			return w.span
		}
		if !w.follows {
			return w.span
		}
	}
	return n.askWidths(f, s, height)
}

// keepsWidths is CanUseCachedIntrinsicInlineSizes: no percentage of the width of the parent counts inside.
func (n *Node) keepsWidths() bool {
	s := &n.Style
	if n.partPadding() {
		return false
	}
	return !s.grids() || s.Min[X].Unit != Percent && s.Max[X].Unit != Percent && (s.Ratio == 0 || s.Min[Y].Unit != Percent && s.Max[Y].Unit != Percent)
}

func (n *Node) partPadding() bool {
	return slices.ContainsFunc(n.Style.Padding[:], func(side [2]Length) bool { return side[0].Unit == Percent || side[1].Unit == Percent })
}

func (n *Node) askWidths(f *frame, s space, height float64) span {
	if s.open { // they are asked before the line has given the box its height, and browsers keep that answer
		s.fixed[Y], s.room[Y], s.percent[Y] = false, unknown, unknown
	}
	in := input{known: pair{unknown, height}, parent: s.percent, room: pair{minContent, maxContent}, content: true, seen: height, extent: n.extent(f, s, unknown)}
	in.parent[X] = or(in.parent[X], unknown)
	least := n.compute(in).size[X]
	in.room[X] = maxContent
	return span{least, n.compute(in).size[X]}
}

// extent is FlexLayoutAlgorithm::MainAxisContentExtent: the height that a column may take before its content is known.
func (n *Node) extent(f *frame, s space, width float64) float64 {
	_, most := n.heightLimits(f, s, false, unknown)
	return or(n.height(f, s, unknown, width), most)
}

// enter gives the content of a box its width and the height that it sees.
func (n *Node) enter(f *frame, s space, in input) input {
	width := n.width(f, s)
	in.parent = s.percent
	in.seen, in.extent = n.before(f, s, width), n.extent(f, s, width)
	in.known = pair{width, in.seen}
	in.room = pair{width, or(in.seen, maxContent)}
	in.loose[Y], in.again = !known(in.seen), false
	return in
}

// inside gives the height that the content takes: LayoutResult::IntrinsicBlockSize.
func (n *Node) inside(in input) float64 {
	in.natural, in.baseline, in.final = true, false, false
	return n.compute(in).size[Y]
}

// lay is BlockNode::Layout: it finds the width, lays the content out in the height that it sees, and then finds the height.
func (n *Node) lay(f *frame, s space, in input) (input, output) {
	in = n.enter(f, s, in)
	if p, ok := n.recall(f, s, in); ok {
		p.asked.baseline, p.asked.final = in.baseline, in.final
		return p.in, n.compute(p.asked)
	}
	content := unknown
	if word := n.Style.Size[Y].Unit; n.Style.Ratio > 0 && (word <= Auto || isContent(word)) {
		content = n.inside(in) // only a height that follows from the width may be too low for it
	}
	in.known[Y] = n.height(f, s, content, in.known[X])
	asked := in
	out := n.compute(in)
	in.known[Y], in.again = out.size[Y], in.loose[Y] && !known(n.height(f, s, unknown, in.known[X]))
	n.laid = append(n.laid, laid{asked, in})
	return in, out
}

// recall is CalculateSizeBasedLayoutCacheStatusWithGeometry: a box that gets a size that it had before keeps the layout of then, with
// what its children saw. The last layouts come first.
func (n *Node) recall(f *frame, s space, in input) (laid, bool) {
	holds := n.Style.flexes() || n.Style.grids()
	for _, old := range slices.Backward(n.laid) {
		p := old.in
		loose, height := in.loose[Y], in.seen
		if p.known[X] != in.known[X] || p.collapse != in.collapse || n.partPadding() && p.parent[X] != in.parent[X] || loose && !p.loose[Y] && holds {
			continue
		}
		if loose {
			height = n.height(f, s, n.inside(p), in.known[X])
		}
		if height == p.known[Y] && (loose == p.loose[Y] || !n.mindsHeight()) {
			return old, true
		}
	}
	return laid{}, false
}

// mindsHeight says whether the content of a box changes when its height becomes a base of percentages, and stays the same.
func (n *Node) mindsHeight() bool {
	return n.Style.flexes() || n.Style.grids() || slices.ContainsFunc(n.Children, func(c *Node) bool {
		s := &c.Style
		return flows(c) && (s.Size[Y].Unit == Percent || s.Min[Y].Unit == Percent || s.Max[Y].Unit == Percent)
	})
}

// widthOutOfFlow is ComputeOofInlineDimensions. Where the height is given, the width is never less than the content needs, also
// when the style gives it.
func (n *Node) widthOutOfFlow(f *frame, s space) float64 {
	given := n.Style.Size[Y].Unit > Auto || s.auto[Y] == stretched
	shared := n.Style.Ratio > 0 && (given || s.auto[Y] == fillsRoom) && known(n.height(f, s, unknown, unknown))
	word, held := n.Style.Size[X], false
	auto := Stretch
	if s.auto[X] == fitsContent || s.auto[X] == fillsRoom && given && shared {
		auto, held = FitContent, shared && !cuts(n.Style.Overflow[X])
	}
	if word.Unit <= Auto {
		word.Unit = auto
	}
	ask := func(alone bool) span { return n.wants(f, s, alone) }
	size := n.across(f, s, word, asSize, ask)
	if !known(size) {
		size = ask(false).most
	}
	least, most := n.widthLimits(f, s, held, true, ask)
	return clamp(size, least, most)
}
