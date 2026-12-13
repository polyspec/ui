package layout

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// cell is an item of a grid: from which track it runs in each axis, and over how many.
type cell struct {
	*Node
	auto       [2][2]bool
	align      [2]string
	from, span [2]int
	placed     [2]bool
	circular   bool    // the height is a part of a row that the content decides
	bare       bool    // it has no baseline of its own; when it is circular too, it does not stand on the baseline
	shim       float64 // what a box goes down to stand on the baseline of its row
	baseline   float64
}

// spot is grid-column-start and its like: a line, a span, or neither.
type spot struct{ line, span int }

func parseSpot(s string) (p spot, err error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "auto" {
		return p, nil
	}
	to := &p.line
	if rest, ok := strings.CutPrefix(s, "span "); ok {
		s, to = strings.TrimSpace(rest), &p.span
	}
	*to, err = strconv.Atoi(s)
	if err != nil || *to == 0 || p.span < 0 || *to > maxTracks || *to < -maxTracks {
		return p, fmt.Errorf("layout: '%s' is no line of a grid; lines have numbers from 1 to %d", s, maxTracks)
	}
	return p, nil
}

// grid holds the parsed properties: the syntax is checked when the style is set.
type gridStyle struct {
	template, auto [2]trackList
	start, end     [2]spot
	column, dense  bool
}

// lines gives the first track and the span of an item in an axis of n explicit tracks; open says that the place is free.
func lines(a, b spot, n int) (from, span int, open bool) {
	at := func(l int) int {
		if l > 0 {
			return l - 1
		}
		return n + 1 + l
	}
	switch {
	case a.line != 0 && b.line != 0:
		x, y := at(a.line), at(b.line)
		if x > y {
			x, y = y, x
		}
		return x, max(1, y-x), false
	case a.line != 0:
		return at(a.line), max(1, b.span), false
	case b.line != 0:
		span = max(1, a.span)
		return at(b.line) - span, span, false
	}
	if a.span > 0 {
		return 0, a.span, true
	}
	return 0, max(1, b.span), true
}

type gridder struct {
	*Node
	frame
	in       input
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

func (n *Node) grid(in input) output {
	g := &gridder{Node: n, in: in}
	var size pair
	g.frame, size = n.outer(in)
	size = n.fill(&g.frame, size)
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline {
		return output{size: size, baseline: unknown}
	}
	g.flip[X] = n.Style.RTL
	g.padding, g.border, g.gutter = g.padding.flip(g.flip), g.border.flip(g.flip), g.gutter.flip(g.flip)
	for a := range size {
		g.area[a] = math.Max(0, size[a]-g.inset[a])
		if !known(size[a]) {
			g.area[a] = unknown
		}
	}
	if in.loose[Y] && !known(g.frame.size[Y]) && n.Style.Ratio == 0 {
		g.area[Y] = unknown // the content has decided the height, and does so again
	}
	g.percent = n.base(&g.frame, in, size)
	if known(size[X]) {
		g.percent[X] = g.area[X]
	}
	for a := range g.gap {
		g.gap[a] = orZero(n.Style.Gap[a].of(orZero(g.percent[a])))
	}
	if in.content {
		// The number of repeated tracks follows the limits also when the parent only asks for the content.
		own := plain(n, in.parent)
		g.min, g.max = own.min, own.max
	}
	g.explicitTracks()
	if in.content {
		g.min, g.max = pair{unknown, unknown}, pair{unknown, unknown}
	}
	g.collect()
	g.auto()
	g.implicit()
	free := !known(size[X])
	if free {
		size[X] = g.width()
		g.area[X] = math.Max(0, size[X]-g.inset[X])
		g.percent[X] = g.area[X]
		g.gap[X] = orZero(n.Style.Gap[X].of(g.area[X]))
		if n.Style.Ratio > 0 && !known(size[Y]) {
			size = n.fill(&g.frame, size)
			g.area[Y] = math.Max(0, size[Y]-g.inset[Y])
			g.percent[Y] = g.area[Y]
		}
	}
	g.columns(g.area[X])
	g.rows()
	if g.again() {
		if free {
			size[X] = g.width()
			g.area[X] = math.Max(0, size[X]-g.inset[X])
			g.percent[X] = g.area[X]
		}
		g.columns(g.area[X])
		g.rows()
	}
	if free {
		in.known[X] = size[X]
		return n.compute(in) // percentages have a base now
	}
	if !known(g.area[Y]) {
		total := g.sum(Y)
		if !known(size[Y]) {
			size[Y] = atLeast(clamp(total+g.inset[Y], g.min[Y], g.max[Y]), g.edge[Y])
		}
		g.area[Y] = math.Max(0, size[Y]-g.inset[Y])
		again := g.area[Y]-total > epsilon
		for _, t := range g.source(Y) {
			again = again || t.flexible() || t.low.Unit == Percent || t.high.Unit == Percent || t.fit.Unit == Percent
		}
		if again {
			g.gap[Y] = orZero(n.Style.Gap[Y].of(g.area[Y]))
			g.size(Y, g.area[Y], g.area[Y])
		}
		if in.content && !known(in.known[Y]) {
			size[Y] = g.filled(Y, g.sum(Y)+g.inset[Y])
		}
	}
	for a := range g.tracks {
		g.place(a)
	}
	g.baselines(true)
	if !in.final {
		return output{size: size, baseline: g.firstBaseline()}
	}
	g.finish(size)
	return output{size: size, baseline: g.firstBaseline()}
}

func (g *gridder) style() *gridStyle {
	if g.Style.grid == nil {
		return &gridStyle{}
	}
	return g.Style.grid
}

// explicitTracks repeats the tracks of repeat(auto-fill) as often as they fit.
func (g *gridder) explicitTracks() {
	for a := range g.tracks {
		l := g.style().template[a]
		g.tracks[a] = append([]track{}, l.before...)
		if len(l.repeat) > 0 {
			size, whole := g.area[a], false
			if !known(size) {
				size = g.max[a] - g.inset[a]
			}
			if !known(size) && known(g.min[a]) {
				size, whole = g.min[a]-g.inset[a], true
			}
			count := 1
			if known(size) {
				fixed := func(list []track) (sum float64) {
					for _, t := range list {
						v := t.high.of(size)
						if !known(v) {
							v = t.low.of(size)
						}
						sum += math.Max(atLeast(v, t.low.of(size)), 0) + g.gap[a]
					}
					return sum
				}
				part := fixed(l.repeat)
				free := size + g.gap[a] - fixed(l.before) - fixed(l.after)
				if part > 0 {
					n := free / part
					if whole {
						n = math.Ceil(n - epsilon)
					} else {
						n = math.Floor(n + epsilon)
					}
					count = int(math.Max(1, math.Min(n, float64(maxTracks/len(l.repeat)))))
				}
			}
			for range count {
				for _, t := range l.repeat {
					t.empty = l.fit // until an item stands in it
					g.tracks[a] = append(g.tracks[a], t)
				}
			}
			g.tracks[a] = append(g.tracks[a], l.after...)
		}
		g.explicit[a] = len(g.tracks[a])
	}
}

func (g *gridder) collect() {
	for _, n := range g.Node.items() {
		if !flows(n) {
			continue
		}
		c := &cell{Node: n, auto: autos(n.Style.Margin, g.flip)}
		c.align[X], c.align[Y] = n.Style.JustifySelf, n.Style.AlignSelf
		for a, normal := range []string{g.Style.JustifyItems, g.Style.AlignItems} {
			if w := c.align[a]; w == "" || w == "auto" {
				c.align[a] = normal
			}
			c.align[a] = gridWord(c.align[a], a, g.Style.RTL, n.Style.RTL)
		}
		g.cells = append(g.cells, c)
	}
	sort.SliceStable(g.cells, func(i, j int) bool { return g.cells[i].Style.Order < g.cells[j].Style.Order })
}

// gridWord gives an alignment along the writing of the container.
func gridWord(w string, axis int, rtl, own bool) string {
	safe, w := safely(w)
	turned := axis == X && rtl != own
	switch w {
	case "", "normal", "auto":
		return "normal"
	case "flex-start":
		w = "start"
	case "flex-end":
		w = "end"
	case "self-start":
		if w = "start"; turned {
			w = "end"
		}
	case "self-end":
		if w = "end"; turned {
			w = "start"
		}
	case "left":
		if w = "start"; axis == X && rtl {
			w = "end"
		}
	case "right":
		if w = "end"; axis == Y || rtl {
			w = "start"
		}
	}
	return safe + w
}

// auto gives a place to every item.
func (g *gridder) auto() {
	s := g.style()
	main, over := X, Y // the axis that fills first
	if s.column {
		main, over = Y, X
	}
	taken := map[[2]int]bool{}
	mark := func(c *cell) {
		c.placed = [2]bool{true, true}
		for i := range c.span[X] {
			for j := range c.span[Y] {
				taken[[2]int{c.from[X] + i, c.from[Y] + j}] = true
			}
		}
	}
	free := func(c *cell) bool {
		for i := range c.span[X] {
			for j := range c.span[Y] {
				if taken[[2]int{c.from[X] + i, c.from[Y] + j}] {
					return false
				}
			}
		}
		return true
	}
	first, last := 0, g.explicit[main]
	low := 0
	for _, c := range g.cells {
		own := &gridStyle{}
		if c.Style.grid != nil {
			own = c.Style.grid
		}
		for a := range c.from {
			var open bool
			c.from[a], c.span[a], open = lines(own.start[a], own.end[a], g.explicit[a])
			c.placed[a] = !open
		}
		if c.placed[main] {
			first = min(first, c.from[main])
			last = max(last, c.from[main]+c.span[main])
		}
		if c.placed[over] {
			low = min(low, c.from[over])
		}
		if c.placed[X] && c.placed[Y] {
			mark(c)
		}
	}
	for _, c := range g.cells {
		last = max(last, first+c.span[main])
	}
	ends := map[int]int{}
	for _, c := range g.cells {
		if c.placed[over] && !c.placed[main] {
			at := first
			if end, ok := ends[c.from[over]]; ok && !s.dense {
				at = end
			}
			for c.from[main] = at; !free(c); c.from[main]++ {
			}
			ends[c.from[over]] = c.from[main] + c.span[main]
			last = max(last, c.from[main]+c.span[main])
			mark(c)
		}
	}
	at, line := first, low
	for _, c := range g.cells {
		if c.placed[X] && c.placed[Y] {
			continue
		}
		if s.dense {
			at, line = first, low
		}
		if c.placed[main] {
			if !s.dense && c.from[main] < at {
				line++
			}
			at = c.from[main]
			for c.from[over] = line; !free(c); c.from[over]++ {
			}
			line = c.from[over]
			mark(c)
			continue
		}
		for {
			if at+c.span[main] > last {
				at, line = first, line+1
			}
			c.from[main], c.from[over] = at, line
			if free(c) {
				break
			}
			at++
		}
		mark(c)
	}
}

// implicit adds the tracks that the items need besides the explicit ones.
func (g *gridder) implicit() {
	for a := range g.tracks {
		low, high := 0, g.explicit[a]
		for _, c := range g.cells {
			low, high = min(low, c.from[a]), max(high, c.from[a]+c.span[a])
		}
		pattern := g.style().auto[a].before
		if len(pattern) == 0 {
			pattern = []track{{low: Length{Unit: Auto}, high: Length{Unit: Auto}}}
		}
		all := make([]track, 0, high-low)
		for i := low; i < 0; i++ {
			all = append(all, pattern[((i%len(pattern))+len(pattern))%len(pattern)])
		}
		all = append(all, g.tracks[a]...)
		for i := g.explicit[a]; i < high; i++ {
			all = append(all, pattern[(i-g.explicit[a])%len(pattern)])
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

// source gives the tracks as the style has them, without the sizes of a run.
func (g *gridder) source(axis int) []track { return g.tracks[axis] }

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
	return c.Style.Size[axis].Unit <= Auto && (c.align[axis] == "stretch" || c.align[axis] == "normal") && !c.auto[axis][0] && !c.auto[axis][1]
}

// size sizes the tracks of an axis.
func (g *gridder) size(axis int, room, percent float64) {
	over := 1 - axis
	word := g.Style.JustifyContent
	if axis == Y {
		word = g.Style.AlignContent
	}
	list := g.tracks[axis]
	run := append([]track{}, list...)
	cross := func(c *cell) float64 {
		if axis == Y {
			return g.span(c, X)
		}
		if g.sized {
			return g.span(c, Y)
		}
		// Before the rows are sized, those with a fixed size are known.
		sum := 0.0
		for i := c.from[Y]; i < c.from[Y]+c.span[Y]; i++ {
			t := &g.tracks[Y][i]
			v := t.high.of(g.percent[Y])
			if !known(v) || t.empty {
				return unknown
			}
			sum += atLeast(v, t.low.of(g.percent[Y]))
		}
		return sum + g.gap[Y]*float64(c.span[Y]-1)
	}
	measure := func(c *cell, mode float64, least bool) float64 {
		parent := pair{}
		parent[axis], parent[over] = unknown, cross(c)
		f := box(c.Node, parent, pair{maxContent, maxContent})
		margin := f.margin.sum()
		size := c.fill(&f, f.size)
		if !known(f.size[over]) && c.stretches(over) && known(parent[over]) && !(c.Style.Ratio > 0 && known(f.size[axis])) {
			size[over] = math.Max(f.edge[over], clamp(parent[over]-margin[over], f.min[over], f.max[over]))
			if c.Style.Ratio > 0 && !known(f.size[axis]) {
				size[axis] = c.ratio(&f, over, size[over])
			}
		}
		size[over] = clamp(size[over], f.min[over], f.max[over])
		shim := 0.0
		if axis == Y {
			shim = c.shim
		}
		if least {
			if known(f.size[axis]) {
				return math.Max(clamp(f.size[axis], f.min[axis], f.max[axis]), f.edge[axis]) + margin[axis] + shim
			}
			if known(f.min[axis]) {
				return math.Max(f.min[axis], f.edge[axis]) + margin[axis] + shim
			}
			if hides(c.Style.Overflow[X]) || hides(c.Style.Overflow[Y]) {
				return f.edge[axis] + margin[axis] + shim
			}
			automatic, flexible, fixed := false, false, 0.0
			for i := c.from[axis]; i < c.from[axis]+c.span[axis]; i++ {
				t := &run[i]
				automatic = automatic || t.lowAuto()
				flexible = flexible || t.flexible()
				fixed += t.high.of(percent) // not known as soon as one is not fixed
			}
			if !automatic || flexible && c.span[axis] > 1 {
				return f.edge[axis] + margin[axis] + shim
			}
			size := atMost(c.content(f, size, parent, axis, minContent), f.max[axis]) + margin[axis] + shim
			if known(fixed) && (c.Style.Size[axis].Unit <= Auto || c.Style.Size[axis].Unit == Percent) {
				size = math.Min(size, fixed+g.gap[axis]*float64(c.span[axis]-1))
			}
			return math.Max(size, f.edge[axis]+margin[axis]+shim)
		}
		if known(size[axis]) {
			return math.Max(clamp(size[axis], f.min[axis], f.max[axis]), f.edge[axis]) + margin[axis] + shim
		}
		return math.Max(clamp(c.content(f, size, parent, axis, mode), f.min[axis], f.max[axis]), f.edge[axis]) + margin[axis] + shim
	}
	z := &sizing{constrained: axis == X && !definite(room), tracks: run, items: g.cells, axis: axis, gap: g.gap[axis], room: room, percent: percent,
		stretch: word == "" || word == "normal" || word == "stretch",
		size:    func(c *cell, mode float64) float64 { return measure(c, mode, false) },
		least:   func(c *cell) float64 { return measure(c, minContent, true) }}
	z.run()
	for i := range run {
		// The sizes of this run, and the words of the style for the next one.
		list[i].base, list[i].limit = run[i].base, run[i].limit
	}
	g.positions(axis)
}

func (c *cell) content(f frame, size, parent pair, axis int, mode float64) float64 {
	in := input{known: size, parent: parent, room: pair{maxContent, maxContent}}
	in.known[axis], in.room[axis] = unknown, mode
	if over := 1 - axis; !known(in.known[over]) && known(parent[over]) {
		in.room[over] = math.Max(0, parent[over]-f.margin.sum()[over])
	}
	return c.Node.compute(in).size[axis]
}

// width gives the width of a grid that its content and its room decide.
func (g *gridder) width() float64 {
	room := g.in.room[X]
	under := func(constraint float64) float64 {
		g.size(X, constraint, unknown)
		return g.sum(X)
	}
	var content float64
	if !definite(room) {
		content = under(room)
	} else {
		content = math.Min(under(maxContent), math.Max(under(minContent), atMost(room, g.max[X])-g.inset[X]))
	}
	size := atLeast(clamp(content+g.inset[X], g.min[X], g.max[X]), g.edge[X])
	if g.in.content {
		size = g.filled(X, size)
	}
	return size
}

// filled gives the size of the content for a parent that asks for it alone: automatic tracks fill the least size of the box, so
// that one counts too.
func (g *gridder) filled(axis int, size float64) float64 {
	word := []string{g.Style.JustifyContent, g.Style.AlignContent}[axis]
	if word != "" && word != "normal" && word != "stretch" {
		return size
	}
	for i := range g.tracks[axis] {
		if g.tracks[axis][i].stretches() {
			return atLeast(size, plain(g.Node, g.in.parent).min[axis])
		}
	}
	return size
}

func (g *gridder) columns(room float64) { g.size(X, room, room) }

func (g *gridder) rows() {
	g.baselines(false)
	room := g.area[Y]
	if !known(room) {
		room = maxContent
	}
	g.size(Y, room, g.percent[Y])
	if room == maxContent {
		// A least or greatest height is the room when the content does not fit it.
		total := g.sum(Y)
		flexible := false
		for i := range g.tracks[Y] {
			flexible = flexible || g.tracks[Y][i].flexible()
		}
		if !flexible {
			g.sized = true
			return
		}
		if least := g.min[Y] - g.inset[Y]; known(least) && total < least {
			g.size(Y, least, g.percent[Y])
		} else if most := g.max[Y] - g.inset[Y]; known(most) && total > most {
			g.size(Y, math.Max(0, most), g.percent[Y])
		}
	}
	g.sized = true
}

// again says whether the height of an area can change the width that an item wants.
// tied says whether the width of the box may follow from its height: by a ratio, or by columns that break.
func (n *Node) tied() bool {
	if n.Style.Ratio > 0 || len(n.Children) > 1 && strings.HasPrefix(n.Style.Direction, "column") && strings.HasPrefix(n.Style.Wrap, "wrap") {
		return true
	}
	for _, c := range n.Children {
		if c.tied() {
			return true
		}
	}
	return false
}

func (g *gridder) again() bool {
	free := false
	for i := range g.tracks[X] {
		t := &g.tracks[X][i]
		free = free || intrinsic(t.low) || intrinsic(t.high) || t.flexible()
	}
	if !free {
		return false
	}
	for _, c := range g.cells {
		if c.Node.tied() {
			return true
		}
	}
	return false
}

func (c *cell) based() bool {
	return c.align[Y] == "baseline" && !c.auto[Y][0] && !c.auto[Y][1] && !(c.circular && c.bare)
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
		out := c.Node.compute(input{known: size, parent: area, room: area, baseline: true, loose: [2]bool{false, final && c.loose(f)}})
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
	word := g.Style.JustifyContent
	if axis == Y {
		word = g.Style.AlignContent
	}
	word = gridWord(word, axis, g.Style.RTL, g.Style.RTL)
	n := 0
	for i := range g.tracks[axis] {
		if !g.tracks[axis][i].empty {
			n++
		}
	}
	g.positions(axis)
	free := g.area[axis] - g.sum(axis)
	safe, word := safely(word)
	if free < 0 && (safe != "" || word == "space-around" || word == "space-evenly") {
		word = "start"
	}
	at, between := spread(word, free, n)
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
	margin := f.margin.sum()
	size := f.size
	for a := range size {
		other := 1 - a
		if !known(size[a]) && c.stretches(a) && known(area[a]) && !(c.Style.Ratio > 0 && (known(f.size[other]) || a == Y && c.stretches(X) && c.align[Y] == "normal" || a == X && c.align[X] == "normal" && c.align[Y] == "stretch")) {
			size[a] = math.Max(0, area[a]-margin[a])
		}
		size[a] = atLeast(clamp(size[a], f.min[a], f.max[a]), f.edge[a])
	}
	size = c.fill(&f, size)
	for a := range size {
		size[a] = atLeast(clamp(size[a], f.min[a], f.max[a]), f.edge[a])
	}
	if !known(size[X]) || !known(size[Y]) && !baseline {
		room := pair{math.Max(0, area[X]-margin[X]), or(area[Y]-margin[Y], maxContent)}
		out := c.Node.compute(input{known: size, parent: area, room: room})
		for a := range size {
			if !known(size[a]) && !(a == Y && baseline) {
				size[a] = atLeast(clamp(out.size[a], f.min[a], f.max[a]), f.edge[a])
			}
		}
	}
	f.margin = f.margin.flip(g.flip)
	return size, f
}

// loose says whether the height of an item is no base for percentages, since its content gives it.
func (c *cell) loose(f frame) bool {
	return !known(f.size[Y]) && !c.stretches(Y) && c.Style.Ratio == 0
}

func (g *gridder) finish(size pair) {
	for _, c := range g.cells {
		area := pair{g.span(c, X), g.span(c, Y)}
		own, f := g.item(c, area, false)
		in := input{known: own, parent: area, room: area, final: true}
		in.loose[Y] = c.loose(f)
		c.Node.compute(in)
		var at pair
		for a := range at {
			at[a] = g.tracks[a][c.from[a]].at + inArea(c.align[a], area[a]-own[a]-f.margin.sum()[a], c.auto[a], f.margin[a][0])
			if a == Y && c.based() {
				at[a] += c.shim
			}
			at[a] += g.border[a][0] + g.padding[a][0] + g.gutter[a][0]
			if g.flip[a] {
				at[a] = size[a] - at[a] - own[a]
			}
		}
		c.set(at, own)
		c.shift(area, g.Style.RTL)
	}
	g.absolutes(size)
}

// inArea gives the place of a box from the start of its area.
func inArea(word string, free float64, auto [2]bool, margin float64) float64 {
	switch {
	case auto[0] && auto[1] && free > 0:
		return margin + unit(free/2)
	case auto[0] && free > 0:
		return margin + free
	case auto[0] || auto[1]:
		return margin
	}
	safe, word := safely(word)
	if safe != "" && free < 0 {
		return margin
	}
	switch word {
	case "end":
		return margin + free
	case "center":
		return margin + unit(free/2)
	}
	return margin
}

func (g *gridder) absolutes(size pair) {
	for _, n := range g.Children {
		if n.Style.Display == "none" {
			n.hide()
			continue
		}
		if flows(n) {
			continue
		}
		own := &gridStyle{}
		if n.Style.grid != nil {
			own = n.Style.grid
		}
		// The area reaches from one line to another; without a line it reaches to the edge of the padding.
		var from, to pair
		for a := range size {
			whole := size[a] - g.border.sum()[a] - g.gutter.sum()[a]
			edge := func(p spot, normal float64, start bool) (float64, bool) {
				if p.line == 0 {
					return normal, false
				}
				i := p.line - 1
				if p.line < 0 {
					i = g.explicit[a] + 1 + p.line
				}
				i += g.origin[a]
				list := g.tracks[a]
				switch {
				case i == 0 && len(list) == 0:
					return g.padding[a][0], true
				case i < 0 || i > len(list):
					return normal, false
				case i == len(list) || !start && i > 0:
					return g.padding[a][0] + list[i-1].at + list[i-1].base, true
				}
				for i < len(list)-1 && list[i].empty {
					i++ // an empty track has no room of its own: the line stands after the gap
				}
				return g.padding[a][0] + list[i].at, true
			}
			s, e := own.start[a], own.end[a]
			if s.line != 0 && e.span > 0 {
				e = spot{line: after(s.line, e.span, g.explicit[a])}
			} else if e.line != 0 && s.span > 0 {
				s = spot{line: after(e.line, -s.span, g.explicit[a])}
			} else if s.line != 0 && e.line != 0 && after(s.line, 0, g.explicit[a]) > after(e.line, 0, g.explicit[a]) {
				s, e = e, s
			} else if s.line != 0 && e.line != 0 && after(s.line, 0, g.explicit[a]) == after(e.line, 0, g.explicit[a]) {
				e = spot{}
			}
			from[a], _ = edge(s, 0, true)
			to[a], _ = edge(e, whole, false)
		}
		area := pair{math.Max(0, to[X]-from[X]), math.Max(0, to[Y]-from[Y])}
		beyond := [2][2]float64{}
		for a := range beyond {
			beyond[a] = [2]float64{-from[a], size[a] - g.border.sum()[a] - g.gutter.sum()[a] - from[a]}
		}
		align := [2]string{n.Style.JustifySelf, n.Style.AlignSelf}
		for a, normal := range []string{g.Style.JustifyItems, g.Style.AlignItems} {
			if align[a] == "" || align[a] == "auto" {
				align[a] = normal
			}
			align[a] = gridWord(align[a], a, g.Style.RTL, n.Style.RTL)
		}
		n.absolute(area, beyond, g.flip, g.Style.RTL, g.scrolls(), func(a int) (float64, string) {
			return anchor(align[a], 0, area[a], false)
		}, func(a int, at, length float64) float64 {
			at += from[a] + g.border[a][0] + g.gutter[a][0]
			if g.flip[a] {
				return size[a] - at - length
			}
			return at
		})
	}
}

// after gives the number of the line that stands some tracks after another one, counted from the first line.
func after(line, tracks, explicit int) int {
	if line < 0 {
		line = explicit + 2 + line
	}
	if line += tracks; line <= 0 {
		line -= explicit + 2 // before the first line, only a count from the end can name it
	}
	return line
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
	out := pick.Node.compute(input{known: size, parent: area, room: area, baseline: true, loose: [2]bool{false, pick.loose(f)}})
	top := g.border[Y][0] + g.padding[Y][0] + g.gutter[Y][0] + g.tracks[Y][pick.from[Y]].at
	if pick.based() {
		return top + pick.shim + pick.baseline
	}
	return top + inArea(pick.align[Y], area[Y]-size[Y]-f.margin.sum()[Y], pick.auto[Y], f.margin[Y][0]) + or(out.baseline, size[Y])
}
