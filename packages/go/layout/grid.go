package layout

import (
	"math"
	"slices"
	"sort"
)

// cell is an item of a grid: from which track it runs in each axis, and over how many.
type cell struct {
	*Node
	auto       [2][2]bool
	align      [2]alignment
	from, span [2]int
	over       [2][2]int // its first track, and the one after its last, in the list of the grid
	placed     [2]bool
	circular   bool    // the height is a part of a row that the content decides
	bare       bool    // it has no baseline of its own; when it is circular too, it does not stand on the baseline
	shim       float64 // what a box goes down to stand on the baseline of its row
	baseline   float64
}

// grid holds the parsed properties: the syntax is checked when the style is set.
type gridStyle struct {
	template, auto [2]trackList
	start, end     [2]spot
	column, dense  bool
}

type gridder struct {
	*Node
	frame
	in       input
	used     pair // the border box, as far as it is known
	flip     [2]bool
	tracks   [2][]track
	runs     [2][]run
	lines    [2]lineList
	explicit [2]int
	origin   [2]int // how many implicit tracks stand before line 1
	cells    []*cell
	gap      pair
	start    pair // what the alignment leaves before the tracks
	between  pair // the gap, with what the alignment adds to it
	sized    bool // the rows have their sizes
	area     pair // the content box, as far as it is known
	percent  pair
}

// section is a piece of a run between two edges of items.
type section struct {
	from        int // its first column or row
	first, last int // the tracks that stand for them; the one at k has every (last-first)th of them, from the kth on
}

type lineList struct {
	sections []section
	count    int // of all columns or rows
}

// grid sizes the columns, then the rows, and then places the items.
func (n *Node) grid(in input) output {
	g := n.gridder(in)
	if known(g.used[X]) && known(g.used[Y]) && !in.final && !in.baseline && !in.natural {
		return output{size: g.used, baseline: unknown}
	}
	g.explicitTracks()
	g.collect()
	g.autoPlace()
	g.implicit()
	if !known(g.used[X]) {
		return output{size: pair{g.widths(in.room[X]) + g.inset[X], g.used[Y]}, baseline: unknown}
	}
	g.columns()
	g.rows()
	if in.natural {
		return output{size: pair{g.used[X], g.sum(Y) + g.inset[Y]}, baseline: unknown}
	}
	if again := g.again(false); g.closeRows() || again {
		g.columns()
		g.rows()
	}
	g.baselines(true)
	if in.final {
		g.finish()
	}
	return output{size: g.used, baseline: g.firstBaseline()}
}

func (n *Node) gridder(in input) *gridder {
	g := &gridder{Node: n, in: in}
	f, size := n.outer(in)
	g.frame, g.used = f, size
	g.flip[X] = n.Style.RTL
	g.padding, g.border, g.gutter = mirror(g.padding, g.flip), mirror(g.border, g.flip), mirror(g.gutter, g.flip)
	g.area = n.base(&f, in, g.used)
	g.percent = g.area
	for a := range g.gap {
		g.gap[a] = orZero(n.Style.Gap[a].of(orZero(g.percent[a])))
	}
	return g
}

// explicitTracks repeats the tracks of repeat(auto-fill) as often as they fit.
func (g *gridder) explicitTracks() {
	for a := range g.runs {
		l := g.Style.gridded().template[a]
		runs := append([]run{}, l.before...)
		if len(l.repeat) > 0 {
			runs = append(append(runs, run{tracks: l.repeat, count: g.repeats(&l, a) * len(l.repeat), fit: l.fit}), l.after...)
		}
		g.runs[a], g.explicit[a] = runs, 0
		for _, r := range runs {
			g.explicit[a] += r.count
		}
	}
}

// repeats gives how often the tracks fit into the size, else into the largest size, or fill the least one.
func (g *gridder) repeats(l *trackList, a int) int {
	low, high := g.available(a)
	base := or(g.area[a], low) // of percentages
	if known(g.area[a]) {
		high = g.area[a]
	}
	size := func(list []track, least float64) (sum float64) {
		for _, t := range list {
			low := t.low.of(base)
			sum += math.Max(least, atLeast(or(t.high.of(base), low), low)) + g.gap[a]
		}
		return sum
	}
	fixed := -g.gap[a]
	for _, r := range slices.Concat(l.before, l.after) {
		fixed += size(r.tracks, 0) * float64(r.count/len(r.tracks))
	}
	part := size(l.repeat, 1) // a track of no size counts as 1 px
	if !known(part) {
		return 1
	}
	n := math.Ceil(unit((base - fixed) / part))
	if known(high) {
		n = math.Floor(unit((high - fixed) / part))
	}
	return int(math.Max(1, n))
}

// available is ComputeAvailableSizes: the least and the most that the content box may have before its size is known.
func (g *gridder) available(a int) (least, most float64) {
	f, s := plain(g.Node, g.in.parent), space{percent: g.in.parent}
	if a == X {
		least, most = g.widthLimits(&f, s, false, true, func(bool) span { return span{unknown, unknown} })
	} else {
		least, most = g.heightLimits(&f, s, false, unknown)
	}
	return positive(least - g.inset[a]), positive(most - g.inset[a])
}

func (g *gridder) collect() {
	for _, n := range g.Node.items() {
		if !flows(n) {
			continue
		}
		c := &cell{Node: n, auto: mirror(autos(n.Style.Margin), g.flip), align: g.aligns(n)}
		g.cells = append(g.cells, c)
	}
	sort.SliceStable(g.cells, func(i, j int) bool { return g.cells[i].Style.Order < g.cells[j].Style.Order })
}

// aligns gives the alignments of a child along the writing of the grid.
func (g *gridder) aligns(n *Node) (out [2]alignment) {
	words := [2][2]string{{n.Style.JustifySelf, g.Style.JustifyItems}, {n.Style.AlignSelf, g.Style.AlignItems}}
	for a, w := range words {
		out[a] = direction{vertical: a == Y, rtl: g.Style.RTL, own: n.Style.RTL}.resolve(own(w[0], w[1]))
	}
	return out
}

// spread gives the alignment of the tracks.
func (g *gridder) spread(axis int) alignment {
	word := []string{g.Style.JustifyContent, g.Style.AlignContent}[axis]
	return direction{vertical: axis == Y, rtl: g.Style.RTL, own: g.Style.RTL}.resolve(word)
}

// implicit adds the tracks that the items need besides the explicit ones.
func (g *gridder) implicit() {
	for a := range g.tracks {
		explicit, low := g.explicit[a], 0
		for _, c := range g.cells {
			low = min(low, c.from[a])
		}
		high := low // the line where the last item or the last explicit track ends
		if explicit > 0 {
			high = explicit
		}
		for _, c := range g.cells {
			high = max(high, c.from[a]+c.span[a])
		}
		pattern := g.Style.gridded().auto[a].before
		var part []track
		for _, r := range pattern {
			for range r.count {
				part = append(part, r.tracks[len(part)%len(r.tracks)])
			}
		}
		if len(part) == 0 {
			part = []track{{low: Length{Unit: Auto}, high: Length{Unit: Auto}}}
		}
		runs := g.runs[a]
		last := 0 // where the tracks before the explicit ones end: without explicit ones these are all
		if explicit == 0 {
			last = high
		}
		if low < last {
			runs = append([]run{{tracks: part, count: last - low, phase: (low%len(part) + len(part)) % len(part)}}, runs...)
		}
		if explicit > 0 && high > explicit {
			runs = append(runs, run{tracks: part, count: high - explicit})
		}
		for _, c := range g.cells {
			c.from[a] -= low
		}
		g.origin[a] = -low
		g.cutRuns(a, runs)
	}
}

// cutRuns cuts the runs of an axis where items begin and end.
func (g *gridder) cutRuns(a int, runs []run) {
	edges, l := []int{}, &g.lines[a]
	for _, c := range g.cells {
		edges = append(edges, c.from[a], c.from[a]+c.span[a])
	}
	slices.Sort(edges)
	edges = slices.Compact(edges)
	for _, r := range runs {
		for done := 0; done < r.count; {
			for len(edges) > 0 && edges[0] <= l.count {
				edges = edges[1:]
			}
			n, first := r.count-done, len(g.tracks[a])
			if len(edges) > 0 {
				n = min(n, edges[0]-l.count)
			}
			for k := range min(n, len(r.tracks)) {
				t := r.tracks[(r.phase+done+k)%len(r.tracks)]
				t.count, t.empty = part(n, k, len(r.tracks)), r.fit
				g.tracks[a] = append(g.tracks[a], t)
			}
			l.sections = append(l.sections, section{l.count, first, len(g.tracks[a])})
			l.count, done = l.count+n, done+n
		}
	}
	for _, c := range g.cells {
		c.over[a] = [2]int{g.lines[a].sections[g.section(a, c.from[a])].first, g.lines[a].sections[g.section(a, c.from[a]+c.span[a]-1)].last}
		for i := c.over[a][0]; i < c.over[a][1]; i++ {
			g.tracks[a][i].empty = false
		}
	}
}

// part gives how many of n tracks are the kth of a list, when the list repeats itself.
func part(n, k, length int) int { return max(0, n-k+length-1) / length }

// section finds the one that holds a column or a row.
func (g *gridder) section(a, i int) int {
	l := g.lines[a].sections
	return sort.Search(len(l), func(k int) bool { return l[k].from > i }) - 1
}

// within is ComputeTrackOffsetInRange: the size of the first n columns or rows of a section, without the room between them. The
// steps of 1/64 px that a whole number of them does not share go to the first ones.
func (g *gridder) within(a int, s section, n int) float64 {
	sum := 0
	for k, t := range g.tracks[a][s.first:s.last] {
		size, held := int(t.base*64), part(n, k, s.last-s.first)
		sum += held*(size/t.count) + min(held, size%t.count)
	}
	return float64(sum) / 64
}

// before gives the place where a column or a row begins. An empty one has no room of its own: there the next one would begin.
func (g *gridder) before(a, i int) float64 {
	s := g.lines[a].sections[g.section(a, i)]
	t := &g.tracks[a][s.first]
	if !t.empty {
		n := i - s.from
		return t.at + g.within(a, s, n) + g.between[a]*float64(n)
	}
	if slices.ContainsFunc(g.tracks[a][:s.first], func(t track) bool { return !t.empty }) {
		return t.at + g.between[a]
	}
	return t.at
}

// behind gives the place where the one before a line ends.
func (g *gridder) behind(a, i int) float64 {
	s := g.lines[a].sections[g.section(a, i-1)]
	if n := i - s.from; !g.tracks[a][s.first].empty {
		return g.tracks[a][s.first].at + g.within(a, s, n) + g.between[a]*float64(n-1)
	}
	return g.tracks[a][s.first].at
}

// tracksOf gives the tracks of an item in an axis.
func (g *gridder) tracksOf(c *cell, axis int) []track {
	return g.tracks[axis][c.over[axis][0]:c.over[axis][1]]
}

// end gives the place where a track ends.
func (g *gridder) end(t *track, axis int) float64 {
	if t.empty {
		return t.at
	}
	return t.at + t.base + g.between[axis]*float64(t.count-1)
}

// span gives the size of the area of an item in an axis whose tracks are sized.
func (g *gridder) span(c *cell, axis int) float64 {
	t := g.tracksOf(c, axis)
	return g.end(&t[len(t)-1], axis) - t[0].at
}

// positions sets the places of the tracks.
func (g *gridder) positions(axis int) {
	at, seen := g.start[axis], false
	for i := range g.tracks[axis] {
		t := &g.tracks[axis][i]
		if !t.empty && seen {
			at += g.between[axis]
		}
		seen = seen || !t.empty
		t.at = at
		at = g.end(t, axis)
	}
}

func (g *gridder) sum(axis int) float64 {
	if n := len(g.tracks[axis]); n > 0 {
		return g.end(&g.tracks[axis][n-1], axis) - g.start[axis]
	}
	return 0
}

func (c *cell) stretches(axis int) bool {
	return c.Style.Size[axis].Unit <= Auto && c.align[axis].fills() && !c.auto[axis][0] && !c.auto[axis][1]
}

// size sizes the tracks of an axis in a room.
func (g *gridder) size(axis int, room, percent float64) {
	z := &sizing{gridder: g, axis: axis, over: 1 - axis, between: g.gap[axis], space: room, base: percent, list: slices.Clone(g.tracks[axis])}
	z.run()
	for i := range z.list {
		g.tracks[axis][i].base = z.list[i].base
	}
	g.start[axis], g.between[axis] = 0, g.gap[axis]
	g.positions(axis)
}

// widths is ComputeMinMaxSizes: the width that the items want when the columns have no room, or all that they want. An item whose
// width follows from its height asks again when the rows have theirs.
func (g *gridder) widths(room float64) float64 {
	g.size(X, room, unknown)
	g.rows()
	if g.again(true) {
		g.size(X, room, unknown)
	}
	return g.sum(X)
}

func (g *gridder) columns() {
	g.size(X, g.area[X], g.area[X])
	g.place(X) // the room between the columns belongs to what spans them, and may change its height
}

// closeRows is the second half of ComputeGridGeometry: the height of the box, when the content has a say in it. It says whether the
// tracks are sized once more.
func (g *gridder) closeRows() (again bool) {
	if known(g.area[Y]) && (g.Style.Ratio == 0 || cuts(g.Style.Overflow[Y]) || g.Style.Min[Y].Unit > Auto) {
		return false
	}
	if !known(g.used[Y]) {
		g.used[Y] = g.limit(Y, g.sum(Y)+g.inset[Y])
	}
	g.area[Y] = positive(g.used[Y] - g.inset[Y])
	g.percent[Y] = g.area[Y]
	g.gap[Y] = orZero(g.Style.Gap[Y].of(g.area[Y]))
	again = g.Style.Gap[Y].Unit == Percent || known(g.in.known[Y]) && g.in.loose[Y] && !g.in.again // a parent has fixed the height
	for _, t := range g.tracks[Y] {
		again = again || t.flexible() || t.low.Unit == Percent || t.high.Unit == Percent || t.fit.Unit == Percent
	}
	if !again {
		g.place(Y)
	}
	return again
}

func (g *gridder) rows() {
	g.baselines(false)
	room := g.area[Y]
	if !known(room) {
		room = maxContent
	}
	g.size(Y, room, g.percent[Y])
	g.place(Y)
	g.sized = true
}

// tied says whether the width that a box wants may follow from the height that its parent gives: the box takes its own height from
// there, by a part of it or since the parent stretches it, and has a ratio or something inside that follows from the height.
func (n *Node) tied(stretched bool) bool {
	s := &n.Style
	part := s.Size[Y].Unit == Percent || s.Min[Y].Unit == Percent || s.Max[Y].Unit == Percent
	if s.Size[X].Unit == Px || !part && !(stretched && s.Size[Y].Unit <= Auto) {
		return false
	}
	return s.Ratio > 0 || n.follows()
}

// follows says whether the width that the content wants follows from the height of the box.
func (n *Node) follows() bool {
	s := &n.Style
	switch {
	case s.flexes() && s.column() && s.wraps():
		return n.Measure != nil || slices.ContainsFunc(n.Children, flows) // columns that break
	case !s.grids():
		return slices.ContainsFunc(n.Children, func(c *Node) bool {
			word := own(c.Style.AlignSelf, s.AlignItems)
			return flows(c) && c.tied(s.flexes() && !s.column() && !s.wraps() && (word == "" || word == "normal" || word == "stretch"))
		})
	case !slices.ContainsFunc(n.Children, func(c *Node) bool { return flows(c) && c.tied(true) }):
		return false
	}
	g := n.gridder(input{known: pair{unknown, unknown}, parent: pair{unknown, unknown}, room: pair{maxContent, maxContent}, seen: unknown})
	g.explicitTracks()
	g.collect()
	g.autoPlace()
	g.implicit()
	return slices.ContainsFunc(g.cells, func(c *cell) bool { return g.asked(c, true) && c.Node.tied(c.stretches(Y)) })
}

// asked says whether the columns ask an item for its width. Flexible ones without a least width do so where the width is free.
func (g *gridder) asked(c *cell, free bool) bool {
	return slices.ContainsFunc(g.tracksOf(c, X), func(t track) bool {
		return t.intrinsic() || free && t.flexible() || t.low.Unit == Percent && !known(g.percent[X])
	})
}

// again says whether the rows have given an item another height than it had while the columns were sized, where that can change the
// width that it wants.
func (g *gridder) again(free bool) bool {
	grows := func(t track) bool { v := t.high.of(g.percent[Y]); return !(v == t.low.of(g.percent[Y])) }
	return slices.ContainsFunc(g.cells, func(c *cell) bool {
		return g.asked(c, free) && slices.ContainsFunc(g.tracksOf(c, Y), grows) && c.Node.tied(c.stretches(Y))
	})
}

func (c *cell) based() bool {
	return c.align[Y].place == baseline && !c.auto[Y][0] && !c.auto[Y][1] && !(c.circular && c.bare)
}

// baselines moves the boxes of a row that stand on one line.
func (g *gridder) baselines(final bool) {
	rows := map[int]float64{}
	for _, c := range g.cells {
		c.shim, c.circular, c.bare = 0, false, false
		for _, t := range g.tracksOf(c, Y) {
			c.circular = c.circular || c.Style.Size[Y].Unit == Percent && (intrinsic(t.low) || intrinsic(t.high) || t.flexible())
		}
		if !c.based() {
			continue
		}
		area := pair{g.span(c, X), unknown}
		if final {
			area[Y] = g.span(c, Y)
		}
		f, _, out := g.item(c, area, input{baseline: true})
		if c.bare = !known(out.baseline); !c.based() {
			continue
		}
		c.baseline = or(out.baseline, out.size[Y]) + f.margin[Y][0]
		if lowest, ok := rows[c.from[Y]]; !ok || c.baseline > lowest {
			rows[c.from[Y]] = c.baseline
		}
	}
	for _, c := range g.cells {
		if c.based() {
			c.shim = rows[c.from[Y]] - c.baseline
		}
	}
}

// place is FinalizeSetsGeometry: it spreads the tracks in the content box. A second call finds the room between the tracks that the
// first has given them, and adds to it, as in browsers.
func (g *gridder) place(axis int) {
	n := 0
	for _, t := range g.tracks[axis] {
		if !t.empty {
			n += t.count
		}
	}
	free := g.area[axis] - g.sum(axis)
	if !known(free) || len(g.tracks[axis]) == 0 {
		return
	}
	at, between := g.spread(axis).fitting(free, false).spread(free, n)
	g.start[axis] = at
	g.between[axis] += unit(between)
	g.positions(axis)
}

// offer is CreateConstraintSpace of the grid: the area of an item. An automatic margin takes the room before the item does.
func (c *cell) offer(area pair) space {
	s := space{room: area, percent: area}
	for a := range area {
		if c.auto[a][0] || c.auto[a][1] {
			continue
		} else if c.align[a].place == stretch {
			s.auto[a] = stretched
		} else if c.align[a].place == normal {
			s.auto[a] = fillsRoom
		}
	}
	return s
}

// item lays an item out in its area.
func (g *gridder) item(c *cell, area pair, in input) (frame, input, output) {
	f := plain(c.Node, area)
	in, out := c.lay(&f, c.offer(area), in)
	f.margin = mirror(f.margin, g.flip)
	return f, in, out
}

func (g *gridder) finish() {
	for _, c := range g.cells {
		area := pair{g.span(c, X), g.span(c, Y)}
		f, in, _ := g.item(c, area, input{})
		own := in.known
		in.final = true
		c.Node.compute(in)
		var at pair
		for a := range at {
			at[a] = g.tracksOf(c, a)[0].at + f.margin[a][0] + c.align[a].within(area[a]-own[a]-f.margin.sum()[a], c.auto[a], false)
			if a == Y && c.based() {
				at[a] += c.shim
			}
			at[a] += g.border[a][0] + g.padding[a][0] + g.gutter[a][0]
			if g.flip[a] {
				at[a] = g.used[a] - at[a] - own[a]
			}
		}
		c.set(at, own)
		c.shift(area, g.Style.RTL)
	}
	g.outOfFlow(g.used)
}

func (g *gridder) firstBaseline() float64 {
	var pick *cell
	for _, c := range g.cells {
		if pick == nil || c.from[Y] < pick.from[Y] || c.from[Y] == pick.from[Y] && (c.based() && !pick.based() || c.based() == pick.based() && c.from[X] < pick.from[X]) {
			pick = c
		}
	}
	if pick == nil {
		return unknown
	}
	area := pair{g.span(pick, X), g.span(pick, Y)}
	f, in, out := g.item(pick, area, input{baseline: true})
	size := in.known
	top := g.border[Y][0] + g.padding[Y][0] + g.gutter[Y][0] + g.tracksOf(pick, Y)[0].at
	if pick.based() {
		return top + pick.shim + pick.baseline
	}
	return top + f.margin[Y][0] + pick.align[Y].within(area[Y]-size[Y]-f.margin.sum()[Y], pick.auto[Y], false) + or(out.baseline, size[Y])
}
