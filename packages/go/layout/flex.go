package layout

import (
	"math"
	"slices"
)

// A container lays its items out from the start of each axis. When the axis runs the other way (right to left, row-reverse,
// wrap-reverse), the edges of all boxes are swapped before and the places are mirrored at the end. So no step in between knows of it.

type item struct {
	*Node
	frame
	align          alignment
	auto           [2][2]bool // the margins that take free room
	own            pair       // the sizes of the style, without the ratio
	base, innerMin float64    // the flex base size, and the least main size
	hypothetical   float64
	firm           bool // the style alone gives the flex base size
	target         float64
	frozen         bool
	violation      float64
	cross          float64 // the used cross size
	line           float64 // from the start of the cross axis to what the baseline alignment brings together
	at             pair
}

type line struct {
	items    []*item
	cross    float64
	baseline float64
	at       float64
}

type flexer struct {
	*Node
	in              input
	frame           // of the container
	main, over      int
	flip, reversed  [2]bool // runs from the right or the bottom, and runs against the writing
	inner           pair    // the content box, as far as it is known
	percent         pair    // the base of the percentages of the items
	gap             pair
	items           []*item
	lines           []*line
	wrap            bool
	wide            map[*Node]float64 // the width that each item has while the columns find theirs
	justify, spread alignment         // of the items of a line, and of the lines
}

func (n *Node) flex(in input) output {
	c, size := n.flexer(in)
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline {
		return output{size: size, baseline: unknown}
	}
	room := c.room(size)
	if !known(size[X]) && c.main == Y && c.wrap {
		in.known[X] = c.fitted(c.columnWidths(room))
		return n.compute(in)
	}
	if !known(size[X]) && c.main == Y && definite(in.room[X]) {
		in.known[X] = c.columnWidth()
		return n.compute(in)
	}
	c.collect(room)
	c.breakLines(room)
	if !known(size[X]) && c.main == X {
		// With its width known, the box is laid out anew: percentages have a base now.
		in.known[X] = c.fitted(c.rowWidths(room))
		return n.compute(in)
	}
	if !known(size[Y]) && c.main == Y {
		size = c.columnHeight(size, room)
	}
	for _, l := range c.lines {
		c.flexible(l)
	}
	c.crossSizes(c.room(size))
	size[c.over] = c.closeLines(size[c.over])
	c.usedCross()
	if in.final || in.baseline {
		c.place()
	}
	if in.final {
		c.percent = n.base(&c.frame, in, size)
		c.finish(size)
	}
	return output{size: size, baseline: c.firstBaseline(size)}
}

// flexer reads the style of the container.
func (n *Node) flexer(in input) (*flexer, pair) {
	s := &n.Style
	c := &flexer{Node: n, in: in, wrap: s.wraps()}
	f, size := n.outer(in)
	c.frame, size = f, n.fill(&f, size)
	if s.column() {
		c.main = Y
	}
	c.over = 1 - c.main
	c.reversed[c.main] = s.Direction == "row-reverse" || s.Direction == "column-reverse"
	c.reversed[c.over] = s.Wrap == "wrap-reverse"
	c.flip = [2]bool{c.reversed[X] != s.RTL, c.reversed[Y]}
	c.padding, c.border, c.gutter = mirror(c.padding, c.flip), mirror(c.border, c.flip), mirror(c.gutter, c.flip)
	c.percent = n.base(&c.frame, in, size)
	for a := range c.gap {
		c.gap[a] = orZero(s.Gap[a].of(orZero(c.percent[a])))
	}
	c.justify = c.along(c.main, s.RTL).resolve(s.JustifyContent).or(start)
	c.spread = c.along(c.over, s.RTL).resolve(s.AlignContent).or(stretch)
	return c, size
}

func (s *Style) column() bool { return s.Direction == "column" || s.Direction == "column-reverse" }
func (s *Style) wraps() bool  { return s.Wrap == "wrap" || s.Wrap == "wrap-reverse" }

// along gives the direction of an axis for a box with its own writing.
func (c *flexer) along(axis int, own bool) direction {
	return direction{vertical: axis == Y, rtl: c.Style.RTL, own: own, reversed: c.reversed[axis]}
}

// room sets the content box and gives the room of the items, which is no number where the content decides.
func (c *flexer) room(size pair) (room pair) {
	for a := range size {
		c.inner[a] = atLeast(size[a]-c.inset[a], 0)
		switch {
		case known(c.inner[a]):
			room[a] = c.inner[a]
		case definite(c.in.room[a]):
			room[a] = positive(atMost(c.in.room[a], c.max[a]) - c.inset[a])
		default:
			room[a] = c.in.room[a]
		}
	}
	return room
}

func (c *flexer) collect(room pair) {
	nodes := c.Node.items()
	all := make([]item, 0, len(nodes))
	c.items = make([]*item, 0, len(nodes))
	for _, n := range nodes {
		if flows(n) {
			all = append(all, c.newItem(n, room))
			c.items = append(c.items, &all[len(all)-1])
		}
	}
	slices.SortStableFunc(c.items, func(a, b *item) int { return a.Style.Order - b.Style.Order })
	for _, i := range c.items {
		ask := c.content(i, room)
		i.base = c.baseSize(i, ask, room)
		i.innerMin = c.leastSize(i, ask)
		i.hypothetical = clamp(i.base, i.innerMin, i.max[c.main])
	}
}

func (c *flexer) newItem(n *Node, room pair) item {
	i := item{Node: n, frame: box(n, c.percent, room), auto: mirror(autos(n.Style.Margin), c.flip)}
	i.own = i.size
	i.size = n.fill(&i.frame, i.size)
	i.margin, i.padding, i.border = mirror(i.margin, c.flip), mirror(i.padding, c.flip), mirror(i.border, c.flip)
	i.align = c.along(c.over, n.Style.RTL).resolve(own(n.Style.AlignSelf, c.Style.AlignItems)).or(stretch)
	if n.Style.Ratio > 0 && c.stretches(&i) {
		// The size of the line gives the cross size, so the ratio does not bring the limits over.
		plain := plain(n, c.percent)
		i.min[c.over], i.max[c.over] = plain.min[c.over], plain.max[c.over]
		if c.firmCross() {
			i.min, i.max = plain.min, plain.max
		}
	}
	return i
}

// own gives the word of a box, or the one that its parent has for all.
func own(word, parent string) string {
	if word == "" || word == "auto" {
		return parent
	}
	return word
}

func (c *flexer) stretches(i *item) bool {
	o := c.over
	return i.align.place == stretch && i.Style.Size[o].Unit <= Auto && !i.auto[o][0] && !i.auto[o][1] && !known(i.own[o])
}

// firmCross says whether the cross size of the container decides the one of an item. A height that the content gave does not.
func (c *flexer) firmCross() bool { return known(c.inner[c.over]) && !(c.over == Y && c.in.loose[Y]) }

// content gives the input that asks an item for the size of its content along the main axis.
func (c *flexer) content(i *item, room pair) input {
	m, o := c.main, c.over
	cross := i.size[o]
	if c.firmCross() && !c.wrap && c.stretches(i) {
		cross = c.inner[o] - i.margin.sum()[o]
	}
	cross = clamp(cross, i.min[o], i.max[o])
	if c.wide != nil {
		cross = c.wide[i.Node]
	}
	ask := input{parent: c.percent, content: true}
	ask.room[o] = i.roomIn(room[o], o)
	if m == Y && !known(cross) {
		// The height of a content needs its width.
		fit := input{known: pair{unknown, unknown}, parent: c.percent, room: pair{ask.room[X], maxContent}}
		cross = clamp(i.Node.compute(fit).size[X], i.min[X], i.max[X])
	}
	ask.known[m], ask.known[o] = unknown, cross
	ask.room[o] = clamp(ask.room[o], i.min[o], i.max[o])
	ask.room[m] = maxContent
	if room[m] == minContent {
		ask.room[m] = minContent
	}
	return ask
}

// roomIn gives the room of an item inside of its margins.
func (i *item) roomIn(room float64, axis int) float64 {
	if !definite(room) {
		return room
	}
	return positive(room - i.margin.sum()[axis])
}

// baseSize gives the main size of an item before it grows or shrinks: from flex-basis, the size, the ratio or the content.
func (c *flexer) baseSize(i *item, ask input, room pair) float64 {
	m, s := c.main, &i.Style
	basis, word := s.Basis.of(c.percent[m]), s.Basis.Unit
	if m == X && word == Percent && !known(basis) {
		word = Auto // of a width that the content decides
	}
	i.firm = known(basis) || known(i.own[m]) && word <= Auto
	switch {
	case known(basis):
		if s.ContentBox {
			basis += i.edge[m]
		}
		basis = atLeast(basis, i.edge[m])
	case word <= Auto && (known(i.own[m]) || c.stretches(i)):
		basis = i.own[m]
	case word <= Auto:
		basis = i.size[m]
	case word == Stretch || m == X && word >= MinContent && word < Stretch:
		basis = atLeast(i.word(word, m, roomOr(room[m], c.percent[m])-i.margin.sum()[m]), i.edge[m])
	}
	if !known(basis) {
		basis = i.ratio(&i.frame, c.over, ask.known[c.over])
	}
	if !known(basis) {
		basis = i.Node.compute(ask).size[m]
	}
	return basis
}

// leastSize gives the size that an item keeps when it shrinks. The automatic one is the size of the content, and no more than the
// size that the style gives.
func (c *flexer) leastSize(i *item, ask input) float64 {
	m, o := c.main, c.over
	if known(i.min[m]) {
		return atLeast(i.min[m], i.edge[m])
	}
	if i.hides() {
		return i.edge[m]
	}
	ask.room[m] = minContent
	least := i.Node.compute(ask).size[m]
	if !known(i.size[m]) {
		least = atLeast(least, i.ratio(&i.frame, o, ask.known[o]))
	}
	return atLeast(atMost(atMost(least, i.size[m]), i.max[m]), i.edge[m])
}

// breakLines fills the lines by the hypothetical sizes. The room never breaks a column, only its own height does.
func (c *flexer) breakLines(room pair) {
	m := c.main
	c.lines = nil
	limit := room[m]
	if m == Y && (!known(c.inner[Y]) || c.gaveHeight()) {
		limit = or(c.mostHeight()-c.inset[Y], maxContent)
	}
	if !c.wrap || limit == maxContent {
		c.lines = []*line{{items: c.items}}
		return
	}
	var l *line
	used := 0.0
	for _, i := range c.items {
		size := i.hypothetical + i.margin.sum()[m]
		if l == nil || limit == minContent || used+c.gap[m]+size > limit+epsilon {
			l, used = &line{}, size
			c.lines = append(c.lines, l)
		} else {
			used += c.gap[m] + size
		}
		l.items = append(l.items, i)
	}
	if l == nil {
		c.lines = []*line{{}}
	}
}

// gaveHeight says whether the height of a column is just the one of its items, which then stand in one line, also where a negative
// margin makes the whole less than its parts.
func (c *flexer) gaveHeight() bool {
	if !c.in.loose[Y] || c.in.content || known(c.frame.size[Y]) || known(c.max[Y]) {
		return false
	}
	return c.length(&line{items: c.items}, func(i *item) float64 { return i.hypothetical }) <= c.inner[Y]
}

// mostHeight gives the height that the style allows, also when the parent asks for the content alone.
func (c *flexer) mostHeight() float64 {
	if !c.in.content {
		return c.max[Y]
	}
	own := plain(c.Node, c.in.parent)
	return clamp(or(own.size[Y], own.max[Y]), own.min[Y], own.max[Y])
}

// columnWidth fits the content of a column into the room. It is never less than the least that the content needs.
func (c *flexer) columnWidth() float64 {
	ask := c.in
	ask.final, ask.baseline = false, false
	if ask.loose[Y] {
		ask.known[Y] = unknown
	}
	return fit(c.in.room[X], func(room float64) float64 {
		ask.room[X] = room
		return c.Node.compute(ask).size[X]
	})
}

// fitted gives the width of the box from the least and the most that its content wants.
func (c *flexer) fitted(least, most float64) float64 {
	return c.limit(X, fit(c.in.room[X]-c.inset[X], func(room float64) float64 {
		if room == minContent {
			return positive(least)
		}
		return positive(most)
	})+c.inset[X])
}

// columnWidths gives the width of columns that break, at the least and at the most. For the most, every item is as wide as it wants,
// and the columns stand side by side; for the least, only the widest item counts.
func (c *flexer) columnWidths(room pair) (least, most float64) {
	room[X] = maxContent
	nodes := map[*Node]float64{}
	for _, n := range c.Node.items() {
		if !flows(n) {
			continue
		}
		f := box(n, c.percent, room)
		ask := input{known: pair{unknown, unknown}, parent: c.percent, room: room}
		nodes[n] = n.compute(ask).size[X]
		ask.room[X] = minContent
		least = math.Max(least, n.compute(ask).size[X]+f.margin.sum()[X])
	}
	c.wide = nodes
	c.collect(room)
	c.breakLines(room)
	for k, l := range c.lines {
		if k > 0 {
			most += c.gap[X]
		}
		above, below := math.Inf(-1), math.Inf(-1)
		widest := 0.0
		for _, i := range l.items {
			i.cross = nodes[i.Node]
			whole := i.cross + i.margin.sum()[X]
			if c.aligned(i) {
				c.stand(i, 0)
				above = math.Max(above, i.line+i.margin[X][0])
				below = math.Max(below, i.cross-i.line+i.margin[X][1])
				whole = above + below
			}
			widest = math.Max(widest, whole)
		}
		most += widest
	}
	c.wide, c.items, c.lines = nil, nil, nil
	return least, math.Max(most, least)
}

// fit gives the size of a content in a room: what it wants, if that fits, or else the room, but never less than it needs.
func fit(room float64, width func(room float64) float64) float64 {
	if most := width(maxContent); most <= room {
		return most
	}
	return math.Max(width(minContent), room)
}

// rowWidths gives the width that the items of a row want, at the least and at the most.
func (c *flexer) rowWidths(room pair) (least, most float64) {
	widest := 0.0
	for _, i := range c.items {
		ask := input{known: pair{unknown, unknown}, parent: c.percent, room: pair{minContent, i.roomIn(room[Y], Y)}}
		if known(c.inner[Y]) && !c.wrap && c.stretches(i) {
			ask.known[Y] = clamp(c.inner[Y]-i.margin.sum()[Y], i.min[Y], i.max[Y])
		}
		low := i.Node.compute(ask).size[X]
		ask.room[X] = maxContent
		high, margin := i.Node.compute(ask).size[X], i.margin.sum()[X]
		least += c.wanted(i, low) + margin
		most += c.wanted(i, high) + margin
		widest = math.Max(widest, low+margin)
	}
	gaps := c.gap[X] * float64(max(0, len(c.items)-1))
	least, most = least+gaps, most+gaps
	if c.wrap {
		least = widest // where lines break, the base of an item does not count
	}
	return least, math.Max(most, least)
}

// wanted gives the part of an item in the width of its row: what its content wants, but an item of a firm base that cannot grow or
// shrink to that stays as it is.
func (c *flexer) wanted(i *item, width float64) float64 {
	if i.firm && (width > i.base && i.Style.Grow == 0 || width < i.base && i.Style.Shrink == 0) {
		return i.hypothetical
	}
	return width
}

// columnHeight gives a column the height of its longest line, and breaks the lines anew when a limit has cut it.
func (c *flexer) columnHeight(size, room pair) pair {
	longest := 0.0
	for _, l := range c.lines {
		longest = math.Max(longest, c.length(l, func(i *item) float64 { return i.hypothetical }))
	}
	size[Y] = c.limit(Y, longest+c.inset[Y])
	before := room[Y]
	room = c.room(size)
	if c.wrap && room[Y] != before {
		c.breakLines(room)
	}
	if !known(size[X]) && !c.in.content {
		size = c.fill(&c.frame, size)
	}
	return size
}

// length gives the main size of a line with its margins and gaps.
func (c *flexer) length(l *line, size func(i *item) float64) float64 {
	sum := c.gap[c.main] * float64(max(0, len(l.items)-1))
	for _, i := range l.items {
		sum += size(i) + i.margin.sum()[c.main]
	}
	return sum
}

// flexible gives every item of a line its main size: the free room is shared, the items that hit a limit are frozen, and what is
// left is shared again.
func (c *flexer) flexible(l *line) {
	grow := c.length(l, func(i *item) float64 { return i.hypothetical }) < c.inner[c.main]
	weight := func(i *item) float64 { return i.Style.Grow }
	if !grow {
		weight = func(i *item) float64 { return i.Style.Shrink * (i.base - i.edge[c.main]) }
	}
	open := 0
	for _, i := range l.items {
		i.target = i.base
		i.frozen = grow && (i.Style.Grow == 0 || i.base > i.hypothetical) || !grow && (i.Style.Shrink == 0 || i.base < i.hypothetical)
		if i.frozen {
			i.target = i.hypothetical
		} else {
			open++
		}
	}
	free := func() float64 {
		return c.inner[c.main] - c.length(l, func(i *item) float64 {
			if i.frozen {
				return i.target
			}
			return i.base
		})
	}
	for initial := free(); open > 0; {
		left, factors := free(), 0.0
		for _, i := range l.items {
			if grow && !i.frozen {
				factors += i.Style.Grow
			} else if !i.frozen {
				factors += i.Style.Shrink
			}
		}
		if factors < 1 && math.Abs(initial*factors) < math.Abs(left) {
			left = initial * factors
		}
		open -= c.freeze(l, c.share(l, unit(left), weight))
	}
}

// share gives each item its part of what the ones after it have left, so that the rounded parts add up to the whole. It returns
// how much the limits of the items have added in all.
func (c *flexer) share(l *line, left float64, weight func(i *item) float64) (added float64) {
	all := 0.0
	for _, i := range l.items {
		if !i.frozen {
			all += weight(i)
		}
	}
	for k := len(l.items) - 1; k >= 0; k-- {
		i := l.items[k]
		if i.frozen {
			continue
		}
		i.target = i.base
		if all > 0 {
			part := nearest(left * weight(i) / all)
			i.target += part
			left -= part
			all -= weight(i)
		}
		size := atLeast(clamp(i.target, i.innerMin, i.max[c.main]), i.edge[c.main])
		i.violation, i.target = size-i.target, size
		added += i.violation
	}
	return added
}

// freeze keeps the sizes of the items that went against their limits on the side that counts more.
func (c *flexer) freeze(l *line, added float64) (count int) {
	for _, i := range l.items {
		if !i.frozen && (added == 0 || added > 0 && i.violation > 0 || added < 0 && i.violation < 0) {
			i.frozen = true
			count++
		}
	}
	return count
}

// crossSizes lays the items out with their main size, and gives each line the size of its largest item.
func (c *flexer) crossSizes(room pair) {
	o := c.over
	for _, l := range c.lines {
		above, below := math.Inf(-1), math.Inf(-1)
		for _, i := range l.items {
			c.crossSize(i, room)
			whole := i.cross + i.margin.sum()[o]
			if c.aligned(i) {
				above = math.Max(above, i.line+i.margin[o][0])
				below = math.Max(below, i.cross-i.line+i.margin[o][1])
			}
			if !c.aligned(i) || o == X && !c.wrap {
				l.cross = math.Max(l.cross, whole)
			}
		}
		l.baseline = above
		if o == Y || c.wrap {
			l.cross = math.Max(l.cross, above+below) // a line without a baseline adds nothing
		}
	}
	if c.wrap {
		return
	}
	l := c.lines[0]
	l.cross = or(c.inner[o], positive(clamp(l.cross, c.min[o]-c.inset[o], c.max[o]-c.inset[o])))
}

func (c *flexer) crossSize(i *item, room pair) {
	m, o := c.main, c.over
	ask := input{parent: c.percent, room: room, baseline: c.in.baseline || c.in.final || c.aligned(i)}
	ask.known[m], ask.known[o] = i.target, i.size[o]
	ask.room[m], ask.room[o] = i.target, i.roomIn(room[o], o)
	ask.loose[m] = c.looseMain(i)
	if i.Style.Ratio > 0 && !known(i.own[o]) {
		ask.known[o] = i.ratio(&i.frame, m, i.target)
	}
	if !c.wrap && c.stretches(i) {
		ask.known[o] = or(c.inner[o]-i.margin.sum()[o], ask.known[o])
	}
	ask.known[o] = i.limit(o, ask.known[o])
	out := i.Node.compute(ask)
	i.cross = i.limit(o, out.size[o])
	c.stand(i, or(out.baseline, out.size[Y]))
}

// looseMain says whether the main size of an item is no base for percentages, since the content has given it.
func (c *flexer) looseMain(i *item) bool { return !known(c.percent[c.main]) && !i.firm }

// stand sets the line on which an item stands: its baseline, or in a column its left edge.
func (c *flexer) stand(i *item, baseline float64) {
	i.line = baseline
	if c.over == X {
		i.line = 0
	}
	if c.flip[c.over] {
		i.line = i.cross - i.line
	}
}

// aligned says whether an item stands on the baseline of its line.
func (c *flexer) aligned(i *item) bool {
	return i.align.place == baseline && !i.auto[c.over][0] && !i.auto[c.over][1]
}

// closeLines gives the cross size of the container, and to the lines the room that is left in it.
func (c *flexer) closeLines(size float64) float64 {
	o := c.over
	gaps := c.gap[o] * float64(max(0, len(c.lines)-1))
	total := gaps
	for _, l := range c.lines {
		if o == X && c.in.room[X] == minContent && !known(size) {
			total = math.Max(total, l.cross) // the columns may flow out
		} else {
			total += l.cross
		}
	}
	if !known(size) {
		size = c.limit(o, total+c.inset[o])
		c.inner[o] = positive(size - c.inset[o])
		if c.Style.Gap[o].Unit == Percent && o == X {
			c.gap[X] = c.Style.Gap[X].of(c.inner[X])
			total += c.gap[X]*float64(max(0, len(c.lines)-1)) - gaps
		}
	}
	if free := c.inner[o] - total; c.wrap && c.spread.place == stretch && free > 0 {
		c.stretchLines(free)
	}
	return size
}

func (c *flexer) stretchLines(free float64) {
	part, given := free/float64(len(c.lines)), 0.0
	for k := range c.lines {
		l := c.lines[k]
		if c.reversed[c.over] {
			l = c.lines[len(c.lines)-1-k]
		}
		sum := nearest(part * float64(k+1))
		l.cross += sum - given
		given = sum
	}
}

// usedCross gives the items their cross size in lines that have theirs.
func (c *flexer) usedCross() {
	o := c.over
	for _, l := range c.lines {
		for _, i := range l.items {
			room := l.cross - i.margin.sum()[o]
			if c.stretches(i) {
				i.cross = i.limit(o, room)
			} else if o == X && c.wrap && !known(i.size[X]) && i.cross < room {
				// The widest item has decided the column, and the others may be as wide.
				ask := input{known: pair{unknown, i.target}, parent: c.percent, room: pair{room, i.target}}
				i.cross = i.limit(X, i.Node.compute(ask).size[X])
				c.stand(i, 0)
			}
		}
	}
}

// place gives the items their place in the lines, and the lines theirs in the box.
func (c *flexer) place() {
	m, o := c.main, c.over
	for _, l := range c.lines {
		c.autoMargins(l)
		free := c.inner[m] - c.length(l, func(i *item) float64 { return i.target })
		at, share := 0.0, c.justify.shares(free, len(l.items), c.reversed[m])
		for k, i := range l.items {
			i.at[m] = at + share(k) + i.margin[m][0]
			at += i.target + i.margin.sum()[m] + c.gap[m]
			if i.at[o] = l.baseline - i.line; !c.aligned(i) {
				i.at[o] = i.margin[o][0] + i.align.within(l.cross-i.cross-i.margin.sum()[o], i.auto[o], c.reversed[o])
			}
		}
	}
	if !c.wrap {
		return
	}
	free := c.inner[o] - c.gap[o]*float64(max(0, len(c.lines)-1))
	for _, l := range c.lines {
		free -= l.cross
	}
	at, share := 0.0, c.spread.shares(free, len(c.lines), c.reversed[o])
	for k, l := range c.lines {
		l.at = at + share(k)
		at += l.cross + c.gap[o]
	}
}

// autoMargins shares the free room of a line among the automatic margins.
func (c *flexer) autoMargins(l *line) {
	m, count := c.main, 0.0
	for _, i := range l.items {
		for _, auto := range i.auto[m] {
			if auto {
				count++
			}
		}
	}
	free := c.inner[m] - c.length(l, func(i *item) float64 { return i.target })
	if count == 0 || free <= 0 {
		return
	}
	for _, i := range l.items {
		for s, auto := range i.auto[m] {
			if auto {
				i.margin[m][s] = unit(free / count)
			}
		}
	}
}

// used gives the input of an item that has its final size.
func (c *flexer) used(i *item) input {
	m, o := c.main, c.over
	in := input{parent: c.percent}
	in.known[m], in.known[o] = i.target, i.cross
	in.room = in.known
	in.loose[m], in.loose[o] = c.looseMain(i), !c.stretches(i) && !known(i.size[o])
	return in
}

// finish lays out what is inside of the items, and turns their places into those of the screen.
func (c *flexer) finish(size pair) {
	for _, l := range c.lines {
		for _, i := range l.items {
			in := c.used(i)
			in.final = true
			i.Node.compute(in)
			at := i.at
			at[c.over] += l.at
			for a := range at {
				at[a] += c.border[a][0] + c.padding[a][0] + c.gutter[a][0]
				if c.flip[a] {
					at[a] = size[a] - at[a] - in.known[a]
				}
			}
			i.set(at, in.known)
			i.shift(c.percent, c.Style.RTL)
		}
	}
	c.outOfFlow(size)
}

// firstBaseline gives the one of the item that stands first in the box, which a reversed axis puts last.
func (c *flexer) firstBaseline(size pair) float64 {
	if len(c.lines[0].items) == 0 {
		return unknown
	}
	l := c.lines[0]
	if c.reversed[c.over] {
		l = c.lines[len(c.lines)-1]
	}
	pick := l.items[0]
	if c.reversed[c.main] {
		pick = l.items[len(l.items)-1]
	}
	for _, i := range l.items {
		if c.main == X && c.aligned(i) {
			pick = i
			break
		}
	}
	// The item has its used size now, which may have moved its baseline.
	in := c.used(pick)
	in.baseline = true
	top := pick.at[Y] + c.border[Y][0] + c.padding[Y][0] + c.gutter[Y][0]
	if c.main == X {
		top += l.at
	}
	if c.flip[Y] {
		top = size[Y] - top - in.known[Y]
	}
	return top + or(pick.Node.compute(in).baseline, in.known[Y])
}

// outOfFlow lays out the children that take no room.
func (c *flexer) outOfFlow(size pair) {
	h := c.holder(&c.frame, size, c.flip)
	padding := mirror(c.padding, c.reversed) // from the start of the writing
	for _, n := range c.Children {
		if flows(n) {
			continue
		}
		words := [2]alignment{}
		words[c.main] = alignment{place: c.justify.place}
		words[c.over] = c.along(c.over, n.Style.RTL).resolve(own(n.Style.AlignSelf, c.Style.AlignItems))
		h.static = func(a int) (float64, alignment) {
			// Without insets the box stands where it would stand alone in the content box.
			word := words[a]
			switch word.place {
			case around, evenly:
				word.place = center
			case normal, stretch, between:
				word.place = start
			}
			if c.reversed[a] {
				word.place = word.mirrored()
			}
			if word.place == baseline {
				word.place = start
			}
			return word.point(padding[a][0], h.area[a]-padding[a][1]), word
		}
		n.absolute(h)
	}
}
