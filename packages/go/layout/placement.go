package layout

import (
	"fmt"
	"slices"
	"sort"
	"strings"
)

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
	*to, err = count(s)
	if err != nil || *to == 0 || p.span < 0 {
		return p, fmt.Errorf("layout: '%s' is no line of a grid", s)
	}
	return p, nil
}

// lines gives the first track and the span of an item in an axis of n explicit tracks; open says that the place is free.
func lines(a, b spot, n int) (from, span int, open bool) {
	from, span, open = spots(a, b, n)
	from = max(-maxTracks, min(from, maxTracks-1))
	return from, max(1, min(span, maxTracks-from)), open
}

func spots(a, b spot, n int) (from, span int, open bool) {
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

// placer is GridPlacement: it gives every item its tracks. main is the axis that fills first, over the one of the lines.
type placer struct {
	cells       []*cell
	main, over  int
	dense       bool
	taken       []*cell // those that stand, by the place where they begin
	first, last int     // the tracks of the main axis
	low         int     // the first line
}

// autoPlace places the items: those that name their lines, those that name a line of the second axis, and then all others.
func (g *gridder) autoPlace() {
	s := g.Style.gridded()
	p := &placer{cells: g.cells, main: X, over: Y, dense: s.dense}
	if s.column {
		p.main, p.over = Y, X
	}
	p.last = g.explicit[p.main]
	p.named(g.explicit)
	p.locked()
	p.others()
}

func (p *placer) named(explicit [2]int) {
	for _, c := range p.cells {
		own := c.Style.gridded()
		for a := range c.from {
			var open bool
			c.from[a], c.span[a], open = lines(own.start[a], own.end[a], explicit[a])
			c.placed[a] = !open
		}
		if c.placed[p.main] {
			p.first = min(p.first, c.from[p.main])
			p.last = max(p.last, c.from[p.main]+c.span[p.main])
		}
		if c.placed[p.over] {
			p.low = min(p.low, c.from[p.over])
		}
		if c.placed[X] && c.placed[Y] {
			p.taken = append(p.taken, c)
		}
	}
	for _, c := range p.cells {
		p.last = max(p.last, p.first+c.span[p.main])
	}
	sort.SliceStable(p.taken, func(a, b int) bool { return p.start(p.taken[a]).before(p.start(p.taken[b])) })
}

func (p *placer) locked() {
	ends := map[int]int{}
	for _, c := range p.cells {
		if !c.placed[p.over] || c.placed[p.main] {
			continue
		}
		line := c.from[p.over]
		u := p.begin()
		u.line = line
		if end, ok := ends[line]; ok && !p.dense {
			u.spot = end
		}
		u.fit(c)
		ends[line] = c.from[p.main] + c.span[p.main]
		p.last = max(p.last, ends[line])
	}
}

func (p *placer) others() {
	u, last := p.begin(), [2]int{}
	for _, c := range p.cells {
		if c.placed[X] && c.placed[Y] {
			continue
		}
		// From the beginning, an item like the one before it would come to where that one stands, and go on from there.
		if p.dense && c.span != last {
			u = p.begin()
		}
		last = c.span
		if c.placed[p.main] {
			u.to(c.from[p.main])
			last = [2]int{}
		}
		u.fit(c)
	}
}

// point is a place in the order of the lines, and in a line of the tracks.
type point struct{ line, spot int }

func (a point) before(b point) bool { return a.line < b.line || a.line == b.line && a.spot < b.spot }

func (p *placer) start(c *cell) point { return point{c.from[p.over], c.from[p.main]} }

// end gives the first place from which an item is not in the way any more: its end on its last line.
func (p *placer) end(c *cell) point {
	return point{c.from[p.over] + c.span[p.over] - 1, c.from[p.main] + c.span[p.main]}
}

// cursor is AutoPlacementCursor. It moves forward only. When a line is full it leaps to the line where the first of the items beside
// it ends, and may so pass a free place, as browsers do.
type cursor struct {
	*placer
	point
	next   int     // the first of the taken that begins after the cursor
	beside []*cell // those that reach into the line of the cursor; the one that ends first is the last
	leaps  bool
}

func (p *placer) begin() *cursor {
	return &cursor{placer: p, point: point{p.low, p.first}, leaps: true}
}

// fit moves the cursor to a place where an item fits, and places it there.
func (u *cursor) fit(c *cell) {
	span, most, spot := c.span[u.main], u.last, 0
	if !c.placed[u.over] {
		most -= span // an item with a line of its own may stand behind the last track
	}
	full := func() bool { return spot > most || c.placed[u.main] && spot != u.spot }
	stays := func() bool {
		if full() {
			u.leap(!c.placed[u.main])
			return false
		}
		same := spot == u.spot
		u.to(spot)
		return same
	}
	pass := func(t *cell) { // moves the spot behind an item that is in the way
		if end := u.end(t).spot; spot < end && t.from[u.main] < spot+span {
			spot = end
		}
	}
	if u.spot > most {
		u.leap(!c.placed[u.main])
	}
	for {
		u.update()
		spot = u.spot
		for _, t := range u.beside {
			if pass(t); full() {
				break
			}
		}
		if !stays() {
			continue
		}
		for _, t := range u.taken[u.next:] {
			if t.from[u.over] >= u.line+c.span[u.over] || full() {
				break
			}
			if u.line <= u.end(t).line {
				pass(t)
			}
		}
		if stays() {
			break
		}
	}
	c.from[u.main], c.from[u.over], c.placed = u.spot, u.line, [2]bool{true, true}
	u.taken = slices.Insert(u.taken, u.next, c)
	u.to(u.end(c).spot)
	u.update()
}

// update forgets the items beside the cursor that have ended, and adds those that have begun.
func (u *cursor) update() {
	for n := len(u.beside) - 1; n >= 0; n-- {
		end := u.end(u.beside[n])
		if u.point.before(end) {
			break
		}
		u.leaps = u.leaps && u.line != end.line
		u.beside = u.beside[:n]
	}
	for ; u.next < len(u.taken) && !u.point.before(u.start(u.taken[u.next])); u.next++ {
		t := u.taken[u.next]
		end := u.end(t)
		u.leaps = u.leaps && u.line > end.line
		if u.point.before(end) {
			at := sort.Search(len(u.beside), func(i int) bool { return u.end(u.beside[i]).before(end) })
			u.beside = slices.Insert(u.beside, at, t)
		}
	}
}

// to moves to a spot, and to the next line when the spot lies behind.
func (u *cursor) to(spot int) {
	if spot < u.spot {
		u.line++
	}
	u.spot = spot
}

// leap moves to the next line that may have room.
func (u *cursor) leap(back bool) {
	u.line++
	if n := len(u.beside); u.leaps && n > 0 {
		u.line = u.end(u.beside[n-1]).line + 1
	}
	if back {
		u.spot = u.first
	}
	u.leaps = true
}

// outOfFlow lays out the children that take no room, each in the area that its lines name.
func (g *gridder) outOfFlow(size pair) {
	for _, n := range g.Children {
		if flows(n) {
			continue
		}
		h, align := g.holder(&g.frame, size, g.flip), g.aligns(n)
		for a := range h.area {
			from, to := g.reach(n, a, h.area[a])
			h.limits[a] = [2]float64{h.limits[a][0] - from, h.limits[a][1] - from}
			h.origin[a] += from
			h.area[a] = positive(to - from)
		}
		h.static = func(a int) (float64, alignment) { return align[a].point(0, h.area[a]), align[a] }
		n.absolute(h)
	}
}

// reach gives the area of a box out of the flow: from one line to another, and without a line to the edge of the padding.
func (g *gridder) reach(n *Node, a int, whole float64) (from, to float64) {
	own, explicit := n.Style.gridded(), g.explicit[a]
	s, e := own.start[a], own.end[a]
	switch {
	case s.line != 0 && e.span > 0:
		e = spot{line: after(s.line, e.span, explicit)}
	case e.line != 0 && s.span > 0:
		s = spot{line: after(e.line, -s.span, explicit)}
	case s.line != 0 && e.line != 0:
		first, second := after(s.line, 0, explicit), after(e.line, 0, explicit)
		if first > second {
			s, e = e, s
		} else if first == second {
			e = spot{line: first + 1} // an area is never empty: it is one track then
		}
	}
	return g.edge(s, a, 0, true), g.edge(e, a, whole, false)
}

// edge gives the place of a line, before or after its gap, or normal for a line that the grid does not have.
func (g *gridder) edge(p spot, a int, normal float64, opens bool) float64 {
	if p.line == 0 {
		return normal
	}
	i, l := p.line-1+g.origin[a], &g.lines[a]
	if p.line < 0 {
		i = g.explicit[a] + 1 + p.line + g.origin[a]
	}
	switch {
	case i < 0 || i > l.count:
		return normal
	case l.count == 0: // the only line stands where the tracks would begin
		at, _ := g.spread(a).fitting(g.area[a], false).spread(g.area[a], 0)
		return g.padding[a][0] + at
	case i == l.count || !opens && i > 0:
		return g.padding[a][0] + g.behind(a, i)
	}
	return g.padding[a][0] + g.before(a, i)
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
