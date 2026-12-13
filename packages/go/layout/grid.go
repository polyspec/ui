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
	explicit [2]int
	origin   [2]int // how many implicit tracks stand before line 1
	cells    []*cell
	gap      pair
	sized    bool // the rows have their sizes
	area     pair // the content box, as far as it is known
	percent  pair
}

// grid sizes the columns, then the rows, and then places the items.
func (n *Node) grid(in input) output {
	g := n.gridder(in)
	if known(g.used[X]) && known(g.used[Y]) && !in.final && !in.baseline && !in.natural() {
		return output{size: g.used, baseline: unknown}
	}
	g.explicitTracks()
	g.collect()
	g.autoPlace()
	g.implicit()
	free := !known(g.used[X])
	g.columns(free)
	g.rows()
	if g.again(free) {
		if !known(g.area[Y]) {
			g.close() // the height stays, whatever the rows take then
		}
		g.columns(free)
		g.rows()
	}
	if free {
		in.known[X] = g.used[X]
		return n.compute(in) // percentages have a base now
	}
	if in.natural() {
		g.used[Y] = g.sum(Y) + g.inset[Y]
		return output{size: g.used, baseline: unknown}
	}
	if !known(g.area[Y]) {
		g.closeRows()
	}
	g.place(Y)
	g.baselines(true)
	if in.final {
		g.finish()
	}
	return output{size: g.used, baseline: g.firstBaseline()}
}

func (n *Node) gridder(in input) *gridder {
	g := &gridder{Node: n, in: in}
	f, size := n.outer(in)
	g.frame, g.used = f, n.fill(&f, size)
	g.flip[X] = n.Style.RTL
	g.padding, g.border, g.gutter = mirror(g.padding, g.flip), mirror(g.border, g.flip), mirror(g.gutter, g.flip)
	for a := range g.area {
		g.area[a] = positive(g.used[a] - g.inset[a])
	}
	g.percent = pair{g.area[X], n.base(&f, in, g.used)[Y]}
	if in.loose[Y] && !known(f.size[Y]) && n.share() == 0 {
		g.area[Y] = unknown // the content has decided the height, and does so again
	}
	for a := range g.gap {
		g.gap[a] = orZero(n.Style.Gap[a].of(orZero(g.percent[a])))
	}
	return g
}

// explicitTracks repeats the tracks of repeat(auto-fill) as often as they fit.
func (g *gridder) explicitTracks() {
	for a := range g.tracks {
		l := g.Style.gridded().template[a]
		list := append([]track{}, l.before...)
		if len(l.repeat) > 0 {
			for range g.repeats(&l, a) {
				for _, t := range l.repeat {
					t.empty = l.fit // until an item stands in it
					list = append(list, t)
				}
			}
			list = append(list, l.after...)
		}
		g.tracks[a], g.explicit[a] = list, len(list)
	}
}

// repeats gives how often the tracks fit into the size, else into the largest size, or fill the least one.
func (g *gridder) repeats(l *trackList, a int) int {
	low, high := g.min[a], g.max[a]
	if g.in.content {
		own := plain(g.Node, g.in.parent)
		if g.Style.Ratio > 0 && !known(own.size[X]) {
			g.carry(&own, Y, pair{own.min[Y], own.max[Y]})
		}
		// The limits count for this also when the parent asks for the content alone
		low, high = own.min[a], own.max[a]
	}
	size, round := or(g.area[a], high-g.inset[a]), math.Floor
	if !known(size) {
		size, round = low-g.inset[a], math.Ceil
	}
	if !known(size) {
		return 1
	}
	fixed := func(list []track, least float64) (sum float64) {
		for _, t := range list {
			low := t.low.of(size)
			sum += math.Max(least, atLeast(or(t.high.of(size), low), low)) + g.gap[a]
		}
		return sum
	}
	part := fixed(l.repeat, 1) // a track of no size counts as 1 px
	if !known(part) {
		return 1
	}
	n := round(unit((size + g.gap[a] - fixed(l.before, 0) - fixed(l.after, 0)) / part))
	return int(math.Max(1, math.Min(n, float64(maxTracks/len(l.repeat)))))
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
		low, high := 0, g.explicit[a]
		for _, c := range g.cells {
			low, high = min(low, c.from[a]), max(high, c.from[a]+c.span[a])
		}
		pattern := g.Style.gridded().auto[a].before
		if len(pattern) == 0 {
			pattern = []track{{low: Length{Unit: Auto}, high: Length{Unit: Auto}}}
		}
		all := make([]track, 0, high-low)
		add := func(list, i int) {
			place := ((i % len(pattern)) + len(pattern)) % len(pattern)
			all = append(all, pattern[place])
			all[len(all)-1].list, all[len(all)-1].place = list, place
		}
		for i := low; i < 0; i++ {
			add(-1, i)
		}
		all = append(all, g.tracks[a]...)
		for i := g.explicit[a]; i < high; i++ {
			add(-2, i-g.explicit[a])
		}
		g.tracks[a], g.origin[a] = all, -low
		for _, c := range g.cells {
			c.from[a] -= low
			for i := range c.span[a] {
				all[c.from[a]+i].empty = false
			}
		}
	}
}

// span gives the size of the area of an item in an axis whose tracks are sized.
func (g *gridder) span(c *cell, axis int) float64 {
	t := g.tracks[axis]
	last := c.from[axis] + c.span[axis] - 1
	return t[last].at + t[last].base - t[c.from[axis]].at
}

// positions sets the places of the tracks without alignment.
func (g *gridder) positions(axis int) {
	at, seen := 0.0, false
	for i := range g.tracks[axis] {
		t := &g.tracks[axis][i]
		if !t.empty {
			if seen {
				at += g.gap[axis]
			}
			seen = true
		}
		t.at = at
		at += t.base
	}
}

func (g *gridder) sum(axis int) float64 {
	if n := len(g.tracks[axis]); n > 0 {
		return g.tracks[axis][n-1].at + g.tracks[axis][n-1].base
	}
	return 0
}

func (c *cell) stretches(axis int) bool {
	return c.Style.Size[axis].Unit <= Auto && c.align[axis].fills() && !c.auto[axis][0] && !c.auto[axis][1]
}

// size sizes the tracks of an axis in a room.
func (g *gridder) size(axis int, room, percent float64) {
	list := g.tracks[axis]
	z := &sizing{gridder: g, axis: axis, over: 1 - axis, between: g.gap[axis], space: room, base: percent}
	z.join(list)
	z.run()
	done := make([]int, len(z.list))
	for i := range list {
		// Only the sum counts of the tracks that were sized as one: no item ends between them.
		n := z.of[i]
		t := &z.list[n]
		part := func(k int) float64 { return unit(t.base * float64(k) / float64(t.count)) }
		list[i].base = part(done[n]+1) - part(done[n])
		done[n]++
	}
	g.positions(axis)
}

// columns sizes the columns, after the width of the grid itself when its content and its room decide it.
func (g *gridder) columns(free bool) {
	if free {
		g.used[X] = g.width()
		g.area[X] = positive(g.used[X] - g.inset[X])
		g.percent[X] = g.area[X]
		g.gap[X] = orZero(g.Style.Gap[X].of(g.area[X]))
		if g.share() > 0 && !known(g.used[Y]) {
			g.used = g.fill(&g.frame, g.used)
			g.area[Y] = positive(g.used[Y] - g.inset[Y])
			g.percent[Y] = g.area[Y]
		}
	}
	g.size(X, g.area[X], g.area[X])
	g.place(X) // the room between the columns belongs to what spans them, and may change its height
}

func (g *gridder) width() float64 {
	under := func(room float64) float64 {
		g.size(X, room, unknown)
		return g.sum(X)
	}
	content, room := 0.0, g.in.room[X]
	if definite(room) {
		content = fit(atMost(room, g.max[X])-g.inset[X], under)
	} else {
		content = under(room)
	}
	size := g.limit(X, content+g.inset[X])
	if g.in.content {
		size = g.filled(X, size)
	}
	return size
}

// closeRows gives the grid the height of its rows. Where that height changes a row, the rows are sized again.
func (g *gridder) closeRows() {
	total := g.sum(Y)
	g.close()
	again := g.area[Y]-total > epsilon || known(g.in.known[Y]) && g.in.loose[Y] && !g.in.again // a parent has fixed the height
	for _, t := range g.tracks[Y] {
		again = again || t.flexible() || t.low.Unit == Percent || t.high.Unit == Percent || t.fit.Unit == Percent
	}
	if again {
		g.size(Y, g.area[Y], g.area[Y])
	}
	if g.in.content && !known(g.in.known[Y]) {
		g.used[Y] = g.filled(Y, g.sum(Y)+g.inset[Y])
	}
}

// close gives the grid the height of its rows as they are.
func (g *gridder) close() {
	if !known(g.used[Y]) {
		g.used[Y] = g.limit(Y, g.sum(Y)+g.inset[Y])
	}
	g.area[Y] = positive(g.used[Y] - g.inset[Y])
	g.percent[Y] = g.area[Y]
	g.gap[Y] = orZero(g.Style.Gap[Y].of(g.area[Y]))
}

// filled gives the size of the content for a parent that asks for it alone: automatic tracks fill the least size of the box, so
// that one counts too.
func (g *gridder) filled(axis int, size float64) float64 {
	if !g.spread(axis).fills() {
		return size
	}
	for i := range g.tracks[axis] {
		if g.tracks[axis][i].stretches() {
			return atLeast(size, plain(g.Node, g.in.parent).min[axis])
		}
	}
	return size
}

func (g *gridder) rows() {
	g.baselines(false)
	room := g.area[Y]
	if !known(room) {
		room = maxContent
	}
	g.size(Y, room, g.percent[Y])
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
	switch {
	case s.Ratio > 0:
		return true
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
	g := n.gridder(input{known: pair{unknown, unknown}, parent: pair{unknown, unknown}, room: pair{maxContent, maxContent}})
	g.explicitTracks()
	g.collect()
	g.autoPlace()
	g.implicit()
	return slices.ContainsFunc(g.cells, func(c *cell) bool { return g.asked(c, true) && c.Node.tied(c.stretches(Y)) })
}

// asked says whether the columns ask an item for its width. Flexible ones without a least width do so where the width is free.
func (g *gridder) asked(c *cell, free bool) bool {
	return slices.ContainsFunc(g.tracks[X][c.from[X]:c.from[X]+c.span[X]], func(t track) bool {
		return t.intrinsic() || free && t.flexible() || t.low.Unit == Percent && !known(g.percent[X])
	})
}

// again says whether the rows have given an item another height than it had while the columns were sized, where that can change the
// width that it wants.
func (g *gridder) again(free bool) bool {
	grows := func(t track) bool { v := t.high.of(g.percent[Y]); return !(v == t.low.of(g.percent[Y])) }
	return slices.ContainsFunc(g.cells, func(c *cell) bool {
		return g.asked(c, free) && slices.ContainsFunc(g.tracks[Y][c.from[Y]:c.from[Y]+c.span[Y]], grows) && c.Node.tied(c.stretches(Y))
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
		for _, t := range g.tracks[Y][c.from[Y] : c.from[Y]+c.span[Y]] {
			c.circular = c.circular || c.Style.Size[Y].Unit == Percent && (intrinsic(t.low) || intrinsic(t.high) || t.flexible())
		}
		if !c.based() {
			continue
		}
		area := pair{g.span(c, X), unknown}
		if final {
			area[Y] = g.span(c, Y)
		}
		size, f := g.item(c, area, !final)
		out := c.Node.compute(input{known: size, parent: area, room: area, baseline: true, loose: [2]bool{false, final && c.loose(f)}, again: final && c.loose(f)})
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

// place sets the places of the tracks in the content box.
func (g *gridder) place(axis int) {
	n := 0
	for i := range g.tracks[axis] {
		if !g.tracks[axis][i].empty {
			n++
		}
	}
	g.positions(axis)
	free := g.area[axis] - g.sum(axis)
	at, between := g.spread(axis).fitting(free, false).spread(free, n)
	k := 0
	for i := range g.tracks[axis] {
		t := &g.tracks[axis][i]
		t.at += at + unit(between)*float64(k)
		if !t.empty {
			k++
		} else if k > 0 {
			t.at -= between
		}
	}
}

// item gives the size of an item in its area.
func (g *gridder) item(c *cell, area pair, baseline bool) (pair, frame) {
	f := box(c.Node, area, area)
	if c.share() > 0 && c.align[X].place == stretch && c.stretches(X) {
		own := plain(c.Node, area) // the ratio brings no limits to what the area gives
		f.min[X], f.max[X] = own.min[X], own.max[X]
	}
	margin, size := f.margin.sum(), f.size
	for a := range size {
		if !known(size[a]) && known(area[a]) && c.fillsArea(a, &f) {
			size[a] = positive(area[a] - margin[a])
		}
		size[a] = f.limit(a, size[a])
	}
	if width := c.ratio(&f, Y, size[Y]); known(width) && !known(size[X]) && !known(f.size[Y]) && c.align[Y].place != stretch {
		size[X] = width // not the style has given the height, so the content does not count
	}
	size = c.fill(&f, size)
	for a := range size {
		size[a] = f.limit(a, size[a])
	}
	if !known(size[X]) || !known(size[Y]) && !baseline {
		got := c.Node.compute(input{known: size, parent: area, room: pair{positive(area[X] - margin[X]), or(area[Y]-margin[Y], maxContent)}}).size
		size[X] = or(size[X], f.limit(X, got[X]))
		if !baseline {
			size[Y] = or(size[Y], f.limit(Y, got[Y]))
		}
	}
	f.margin = mirror(f.margin, g.flip)
	return size, f
}

// fillsArea says whether an item takes the size of its area in an axis. Of one with a ratio, only one axis does.
func (c *cell) fillsArea(a int, f *frame) bool {
	if !c.stretches(a) || c.share() == 0 {
		return c.stretches(a)
	}
	if c.align[a].place == stretch || known(f.size[1-a]) {
		return c.align[a].place == stretch
	}
	if a == X {
		return c.align[Y].place != stretch || !c.stretches(Y)
	}
	return !c.stretches(X)
}

// loose says whether the height of an item is no base for percentages, since its content gives it.
func (c *cell) loose(f frame) bool {
	return !known(f.size[Y]) && !c.fillsArea(Y, &f)
}

func (g *gridder) finish() {
	for _, c := range g.cells {
		area := pair{g.span(c, X), g.span(c, Y)}
		own, f := g.item(c, area, false)
		in := input{known: own, parent: area, room: area, final: true}
		in.loose[Y] = c.loose(f)
		in.again = in.loose[Y]
		c.Node.compute(in)
		var at pair
		for a := range at {
			at[a] = g.tracks[a][c.from[a]].at + f.margin[a][0] + c.align[a].within(area[a]-own[a]-f.margin.sum()[a], c.auto[a], false)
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
	size, f := g.item(pick, area, false)
	out := pick.Node.compute(input{known: size, parent: area, room: area, baseline: true, loose: [2]bool{false, pick.loose(f)}, again: pick.loose(f)})
	top := g.border[Y][0] + g.padding[Y][0] + g.gutter[Y][0] + g.tracks[Y][pick.from[Y]].at
	if pick.based() {
		return top + pick.shim + pick.baseline
	}
	return top + f.margin[Y][0] + pick.align[Y].within(area[Y]-size[Y]-f.margin.sum()[Y], pick.auto[Y], false) + or(out.baseline, size[Y])
}
