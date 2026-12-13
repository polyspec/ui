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
	open           bool       // the content gives the height, so percentages of it have no base
	base, innerMin float64    // the flex base size, and the least main size
	hypothetical   float64
	firm           bool // the style alone gives the flex base size
	target         float64
	frozen         bool
	violation      float64
	part           float64 // of the free room that it and the items before it share
	cross          float64 // the used cross size
	line           float64 // from the start of the cross axis to what the baseline alignment brings together
	at             pair
	asked          float64 // the cross size under which the content gave the main size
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
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline && !in.natural {
		return output{size: size, baseline: unknown}
	}
	room := c.room(size)
	if !known(size[X]) && c.main == Y {
		in.known[X] = c.fitted(c.columnWidths(room))
		return n.compute(in)
	}
	c.collect(room)
	c.breakLines(room)
	if !known(size[X]) && c.main == X {
		// With its width known, the box is laid out anew: percentages have a base now.
		in.known[X] = c.fitted(c.rowWidths(room))
		return n.compute(in)
	}
	if in.natural && c.main == Y {
		return output{size: pair{size[X], c.longest() + c.inset[Y]}, baseline: unknown}
	}
	if !known(size[Y]) && c.main == Y {
		size = c.columnHeight(size, room)
	}
	for _, l := range c.lines {
		c.flexible(l)
	}
	c.crossSizes(c.room(size))
	if in.natural {
		return output{size: pair{size[X], c.linesSize() + c.inset[Y]}, baseline: unknown}
	}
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
}

func (c *flexer) newItem(n *Node, room pair) item {
	i := item{Node: n, frame: plain(n, c.percent), auto: mirror(autos(n.Style.Margin), c.flip)}
	i.margin, i.padding, i.border = mirror(i.margin, c.flip), mirror(i.padding, c.flip), mirror(i.border, c.flip)
	i.align = c.along(c.over, n.Style.RTL).resolve(own(n.Style.AlignSelf, c.Style.AlignItems)).or(stretch)
	c.mainSizes(&i)
	return i
}

// offer is BuildSpaceForLayout. The main size is unknown before the line has shared its room, and the cross size of the line before
// the items have theirs.
func (c *flexer) offer(i *item, open bool, main, cross float64) space {
	m, o := c.main, c.over
	s := space{room: c.percent, percent: c.percent}
	s.open = open
	if wide, ok := c.wide[i.Node]; ok && m == Y {
		s.room[X], s.fixed[X] = wide, true
	}
	if known(cross) {
		s.room[o] = cross
	}
	if known(main) {
		s.room[m], s.fixed[m] = main, true
	} else if open {
		s.room[Y], s.percent[Y] = unknown, unknown
	}
	if (known(cross) || !c.wrap && (o == X || known(c.percent[Y]))) && c.stretches(i) {
		s.auto[o] = stretched
	}
	return s
}

// mainSizes is ConstructAndAppendFlexItems: it finds the flex base size and the limits of the main size.
func (c *flexer) mainSizes(i *item) {
	m, f, style := c.main, &i.frame, &i.Style
	basis, child := space{room: c.percent, percent: c.percent}, c.offer(i, m == Y, unknown, unknown)
	across := func(alone bool) span { return i.wants(f, child, alone) }
	down := func(alone bool) float64 {
		in := i.enter(f, child, input{})
		if i.asked = in.known[X]; style.Ratio > 0 && !alone {
			return i.ratio(f, X, in.known[X])
		}
		height := i.inside(in)
		if style.Ratio > 0 {
			least, most := i.widthLimits(f, basis, false, false, across)
			least, most = i.carried(f, X, least, most)
			height = clamp(height, least, most)
		}
		return height
	}
	// main resolves a length; loose says that the content gave the size.
	main := func(l Length) (size float64, loose bool) {
		if m == X {
			size = i.across(f, basis, l, asSize, func(alone bool) span { loose = true; return across(alone) })
			if !known(size) {
				return across(false).most, true
			}
			return size, loose
		}
		size = unknown
		if l.Unit == Stretch && known(basis.room[Y]) {
			size = basis.taken(f)
		} else if l.Unit == Px || l.Unit == Percent {
			size = i.boxed(f, l, Y, basis.percent[Y], asSize)
		}
		if !known(size) {
			return down(false), true
		}
		return size, false
	}
	word := style.Basis
	if word.Unit <= Auto {
		word = style.Size[m]
	}
	if word.Unit <= Auto || word.Unit == Content {
		word = Length{Unit: MaxContent}
	}
	loose := false
	i.base, loose = main(word)
	i.firm, i.open = !loose, m == Y && !known(c.percent[Y]) && loose && style.Ratio == 0

	if m == X {
		i.min[m], i.max[m] = i.widthLimits(f, basis, false, false, across)
	} else {
		content := unknown
		if isContent(style.Min[Y].Unit) || isContent(style.Max[Y].Unit) {
			content = down(false)
		}
		i.min[m], i.max[m] = i.heightLimits(f, basis, false, content)
	}
	if style.Min[m].Unit <= Auto && !cuts(style.Overflow[m]) {
		size := unknown
		if style.Size[m].Unit > Auto {
			if size, loose = main(style.Size[m]); loose && style.Size[m].Unit == Percent && m == X {
				size = unknown
			}
		}
		content := unknown
		if m == X {
			if content = across(false).least; style.Ratio > 0 {
				content = math.Max(content, across(true).least)
			}
		} else if content = down(false); style.Ratio > 0 {
			content = math.Max(content, down(true))
		}
		i.min[m] = atMost(atMost(content, size), i.max[m])
	}
	i.innerMin = i.min[m]
	i.hypothetical = clamp(i.base, i.innerMin, i.max[m])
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
	return i.align.place == stretch && i.Style.Size[o].Unit <= Auto && !i.auto[o][0] && !i.auto[o][1] && !known(i.size[o])
}

// breakLines fills the lines by the hypothetical sizes. The room never breaks a column, only its own height does.
func (c *flexer) breakLines(room pair) {
	m := c.main
	c.lines = nil
	limit := room[m]
	if m == Y && c.in.exact {
		limit = or(positive(c.in.extent-c.inset[Y]), maxContent)
	} else if m == Y && (!known(c.inner[Y]) || c.in.again || c.in.loose[Y] && c.wide != nil) {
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

// mostHeight gives the height that the style allows, also when the parent has given another one or asks for the content alone.
func (c *flexer) mostHeight() float64 {
	own := plain(c.Node, c.in.parent)
	return clamp(or(own.size[Y], own.max[Y]), own.min[Y], own.max[Y])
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

// columnWidths gives the width that a column wants, at the least and at the most: the one of its widest item. Where columns break,
// every item is as wide as it wants for the most, and the columns stand side by side.
func (c *flexer) columnWidths(room pair) (least, most float64) {
	room[X] = maxContent
	wide := map[*Node]float64{}
	for _, n := range c.Node.items() {
		if !flows(n) {
			continue
		}
		f := plain(n, c.percent)
		part, margin := n.contribution(&f, space{room: pair{unknown, c.percent[Y]}, percent: pair{unknown, c.percent[Y]}}), f.margin.sum()[X]
		wide[n] = part.most
		least, most = math.Max(least, part.least+margin), math.Max(most, part.most+margin)
	}
	if !c.wrap {
		return least, math.Max(most, least)
	}
	c.wide = wide
	c.collect(room)
	c.breakLines(room)
	most = c.gap[X] * float64(len(c.lines)-1)
	for _, l := range c.lines {
		for _, i := range l.items {
			i.cross = wide[i.Node]
			c.stand(i, 0)
		}
		c.lineSize(l)
		most += l.cross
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
		s := space{room: pair{unknown, c.percent[Y]}, percent: pair{unknown, c.percent[Y]}}
		if !c.wrap && c.stretches(i) {
			s.auto[Y] = stretched
		}
		part, margin := i.contribution(&i.frame, s), i.margin.sum()[X]
		low, high := part.least, part.most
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
	size[Y] = c.limit(Y, c.longest()+c.inset[Y])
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

// longest gives the main size of the longest line, before its items grow or shrink.
func (c *flexer) longest() (longest float64) {
	for _, l := range c.lines {
		longest = math.Max(longest, c.length(l, func(i *item) float64 { return i.hypothetical }))
	}
	return longest
}

// linesSize gives the cross size of all lines with their gaps.
func (c *flexer) linesSize() float64 {
	total := c.gap[c.over] * float64(max(0, len(c.lines)-1))
	for _, l := range c.lines {
		total += l.cross
	}
	return total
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
	m := c.main
	grow := c.length(l, func(i *item) float64 { return i.hypothetical }) < c.inner[m]
	for _, i := range l.items {
		i.target = i.hypothetical
		i.frozen = grow && (i.Style.Grow == 0 || i.base > i.hypothetical) || !grow && (i.Style.Shrink == 0 || i.base < i.hypothetical)
	}
	initial, _ := c.parts(l, grow)
	for {
		left, factors := c.parts(l, grow)
		if part := unit(initial * factors); factors > 0 && factors < 1 && math.Abs(part) < math.Abs(left) {
			left = part
		}
		if grow && left <= 0 || !grow && left >= 0 {
			return
		}
		added := 0.0
		for k := len(l.items) - 1; k >= 0; k-- {
			i := l.items[k]
			if i.frozen {
				continue
			}
			part := left
			if i.part != 1 {
				part = nearest(left * i.part)
			}
			left -= part
			i.target = atLeast(clamp(i.base+part, i.innerMin, i.max[m]), i.edge[m])
			i.violation = i.target - (i.base + part)
			added += i.violation
		}
		if added == 0 {
			return
		}
		more := false
		for _, i := range l.items {
			if !i.frozen && (added > 0 && i.violation > 0 || added < 0 && i.violation < 0) {
				i.frozen, more = true, true
			}
		}
		if !more {
			return // a size that is no number would go on for ever
		}
	}
}

// parts gives the free room of a line and the sum of the factors, and each item its part of what the items after it leave.
func (c *flexer) parts(l *line, grow bool) (left, factors float64) {
	left = c.inner[c.main] - c.gap[c.main]*float64(max(0, len(l.items)-1))
	weights := 0.0
	for _, i := range l.items {
		left -= i.margin.sum()[c.main]
		if i.frozen {
			left -= i.target
			continue
		}
		left -= i.base
		i.target = i.hypothetical
		factor, weight := i.Style.Grow, i.Style.Grow
		if !grow {
			factor, weight = i.Style.Shrink, i.Style.Shrink*(i.base-i.edge[c.main])
		}
		factors += factor
		weights += weight
		if i.part = 0; weights > 0 {
			i.part = weight / weights // an item without a size has no part
		}
	}
	return left, factors
}

// crossSizes lays the items out with their main size, and gives each line the size of its largest item.
func (c *flexer) crossSizes(room pair) {
	o := c.over
	for _, l := range c.lines {
		for _, i := range l.items {
			c.crossSize(i)
		}
		c.lineSize(l)
	}
	if c.wrap || c.in.natural {
		return
	}
	l := c.lines[0]
	l.cross = or(c.inner[o], positive(clamp(l.cross, c.min[o]-c.inset[o], c.max[o]-c.inset[o])))
}

// lineSize gives a line the size of its largest item, or of the items that stand on its baseline.
func (c *flexer) lineSize(l *line) {
	above, below := math.Inf(-1), math.Inf(-1)
	for _, i := range l.items {
		whole := i.cross + i.margin.sum()[c.over]
		if c.aligned(i) {
			above = math.Max(above, i.line+i.margin[c.over][0])
			below = math.Max(below, i.cross-i.line+i.margin[c.over][1])
			whole = above + below
		}
		l.cross = math.Max(l.cross, whole)
	}
	l.baseline = above
}

func (c *flexer) crossSize(i *item) {
	s := c.offer(i, i.open, i.target, unknown)
	if c.over == X {
		i.cross = i.width(&i.frame, s)
		c.stand(i, 0)
		return
	}
	in, out := i.lay(&i.frame, s, input{baseline: c.in.baseline || c.in.final || c.aligned(i)})
	i.cross = in.known[Y]
	c.stand(i, or(out.baseline, i.cross))
}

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
	total := c.linesSize()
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
			s := c.offer(i, i.open, i.target, l.cross)
			if o == X {
				i.cross = i.width(&i.frame, s)
				c.stand(i, 0)
			} else if c.stretches(i) {
				i.cross = i.height(&i.frame, s, unknown, i.target)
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
	m, count := c.main, 0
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
	// The steps that rounding leaves over are spread among them, from the start of the writing.
	upTo := func(k int) float64 { return nearest(free / float64(count) * float64(k)) }
	k := 0
	for _, i := range l.items {
		for s, auto := range i.auto[m] {
			if !auto {
				continue
			}
			if i.margin[m][s] = upTo(k+1) - upTo(k); c.reversed[m] {
				i.margin[m][s] = upTo(count-k) - upTo(count-k-1)
			}
			k++
		}
	}
}

// used gives the input of an item that has its final size. An item that keeps the size of its measure keeps its layout too, as
// browsers do.
func (c *flexer) used(i *item, l *line) input {
	if c.main == Y && i.open && i.cross == i.asked {
		in, _ := i.lay(&i.frame, c.offer(i, true, unknown, unknown), input{})
		if in.known == (pair{i.cross, i.target}) {
			in.again = true
			return in
		}
	}
	in, _ := i.lay(&i.frame, c.offer(i, i.open, i.target, l.cross), input{})
	in.again = c.main == X && in.loose[Y]
	return in
}

// finish lays out what is inside of the items, and turns their places into those of the screen.
func (c *flexer) finish(size pair) {
	for _, l := range c.lines {
		for _, i := range l.items {
			in := c.used(i, l)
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
	in := c.used(pick, l)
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
