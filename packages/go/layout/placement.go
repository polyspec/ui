package layout

import (
	"fmt"
	"strconv"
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
	*to, err = strconv.Atoi(s)
	if err != nil || *to == 0 || p.span < 0 || *to > maxTracks || *to < -maxTracks {
		return p, fmt.Errorf("layout: '%s' is no line of a grid; lines have numbers from 1 to %d", s, maxTracks)
	}
	return p, nil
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

// placer gives every item its tracks. main is the axis that fills first.
type placer struct {
	cells       []*cell
	main, over  int
	dense       bool
	taken       map[[2]int]bool
	first, last int // the tracks of the main axis
	low         int // the first track of the other one
}

func (p *placer) mark(c *cell) {
	c.placed = [2]bool{true, true}
	for i := range c.span[X] {
		for j := range c.span[Y] {
			p.taken[[2]int{c.from[X] + i, c.from[Y] + j}] = true
		}
	}
}

func (p *placer) free(c *cell) bool {
	for i := range c.span[X] {
		for j := range c.span[Y] {
			if p.taken[[2]int{c.from[X] + i, c.from[Y] + j}] {
				return false
			}
		}
	}
	return true
}

// seek moves an item along an axis until it stands free.
func (p *placer) seek(c *cell, axis, from int) {
	for c.from[axis] = from; !p.free(c); c.from[axis]++ {
	}
	p.mark(c)
}

// autoPlace places the items: those that name their lines, those that name a line of the second axis, and then all others.
func (g *gridder) autoPlace() {
	s := g.Style.gridded()
	p := &placer{cells: g.cells, main: X, over: Y, dense: s.dense, taken: map[[2]int]bool{}}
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
		at := p.first
		if end, ok := ends[c.from[p.over]]; ok && !p.dense {
			at = end
		}
		p.seek(c, p.main, at)
		ends[c.from[p.over]] = c.from[p.main] + c.span[p.main]
		p.last = max(p.last, c.from[p.main]+c.span[p.main])
	}
}

func (p *placer) others() {
	at, line := p.first, p.low
	for _, c := range p.cells {
		if c.placed[X] && c.placed[Y] {
			continue
		}
		if p.dense {
			at, line = p.first, p.low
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
	}
}

// flow places an item at the next free place, line after line.
func (p *placer) flow(c *cell, at, line int) {
	for {
		if at+c.span[p.main] > p.last {
			at, line = p.first, line+1
		}
		c.from[p.main], c.from[p.over] = at, line
		if p.free(c) {
			p.mark(c)
			return
		}
		at++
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
	i, list := p.line-1+g.origin[a], g.tracks[a]
	if p.line < 0 {
		i = g.explicit[a] + 1 + p.line + g.origin[a]
	}
	switch {
	case i < 0 || i > len(list):
		return normal
	case len(list) == 0: // the only line stands where the tracks would begin
		at, _ := g.spread(a).fitting(g.area[a], false).spread(g.area[a], 0)
		return g.padding[a][0] + at
	case i == len(list) || !opens && i > 0:
		return g.padding[a][0] + list[i-1].at + list[i-1].base
	}
	for i < len(list)-1 && list[i].empty {
		i++ // an empty track has no room of its own: the line stands after the gap
	}
	return g.padding[a][0] + list[i].at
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
