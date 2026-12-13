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

// placer gives every item its tracks. main is the axis that fills first.
// stop names the items that look for a place in the same way. Places only fill up, so the next one of them goes on where the last one
// came to stand, and finds what it would find from the beginning.
type stop struct {
	placed [2]bool
	from   int
	span   [2]int
}

type placer struct {
	cells       []*cell
	main, over  int
	dense       bool
	taken       []*cell // those that stand, by their first track in the other axis
	longest     int     // the largest span among them in that axis
	stops       map[stop][2]int
	first, last int // the tracks of the main axis
	low         int // the first track of the other one
}

func (p *placer) mark(c *cell) {
	c.placed = [2]bool{true, true}
	p.taken = slices.Insert(p.taken, p.behind(c.from[p.over]), c)
	p.longest = max(p.longest, c.span[p.over])
}

// behind gives the number of items that begin before a line or at it.
func (p *placer) behind(line int) int {
	return sort.Search(len(p.taken), func(i int) bool { return p.taken[i].from[p.over] > line })
}

// blocks gives an item that stands where another one wants to.
func (p *placer) blocks(c *cell) *cell {
	from := c.from[p.over]
	for _, t := range p.taken[p.behind(from-p.longest):p.behind(from+c.span[p.over]-1)] {
		if t.from[X] < c.from[X]+c.span[X] && c.from[X] < t.from[X]+t.span[X] && t.from[Y] < c.from[Y]+c.span[Y] && c.from[Y] < t.from[Y]+t.span[Y] {
			return t
		}
	}
	return nil
}

// seek moves an item along an axis until it stands free.
func (p *placer) seek(c *cell, axis, from int) {
	c.from[axis] = from
	for t := p.blocks(c); t != nil; t = p.blocks(c) {
		c.from[axis] = t.from[axis] + t.span[axis]
	}
	p.mark(c)
}

// resume gives the place where an item begins to look when no order holds it.
func (p *placer) resume(c *cell) (key stop, at [2]int) {
	key = stop{placed: c.placed, span: c.span}
	for a, placed := range c.placed {
		if placed {
			key.from = c.from[a]
		}
	}
	at, ok := p.stops[key]
	if !ok {
		at[p.main], at[p.over] = p.first, p.low
	}
	return key, at
}

// autoPlace places the items: those that name their lines, those that name a line of the second axis, and then all others.
func (g *gridder) autoPlace() {
	s := g.Style.gridded()
	p := &placer{cells: g.cells, main: X, over: Y, dense: s.dense, stops: map[stop][2]int{}}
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
			p.mark(c)
		}
	}
	for _, c := range p.cells {
		p.last = max(p.last, p.first+c.span[p.main])
	}
}

func (p *placer) locked() {
	ends := map[int]int{}
	for _, c := range p.cells {
		if !c.placed[p.over] || c.placed[p.main] {
			continue
		}
		key, from := p.resume(c)
		at, ok := ends[c.from[p.over]]
		if !ok || p.dense {
			at = from[p.main]
		}
		p.seek(c, p.main, at)
		p.stops[key], ends[c.from[p.over]] = c.from, c.from[p.main]+c.span[p.main]
		p.last = max(p.last, c.from[p.main]+c.span[p.main])
	}
}

func (p *placer) others() {
	at, line := p.first, p.low
	for _, c := range p.cells {
		if c.placed[X] && c.placed[Y] {
			continue
		}
		key, from := p.resume(c)
		if p.dense {
			at, line = from[p.main], from[p.over]
		}
		if c.placed[p.main] {
			if !p.dense && c.from[p.main] < at {
				line++
			}
			p.seek(c, p.over, line)
		} else {
			p.flow(c, at, line)
		}
		at, line = c.from[p.main], c.from[p.over]
		p.stops[key] = c.from
	}
}

// flow places an item at the next free place, line after line.
func (p *placer) flow(c *cell, at, line int) {
	for {
		if at+c.span[p.main] > p.last {
			at, line = p.first, line+1
		}
		c.from[p.main], c.from[p.over] = at, line
		t := p.blocks(c)
		if t == nil {
			p.mark(c)
			return
		}
		at = t.from[p.main] + t.span[p.main]
	}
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
