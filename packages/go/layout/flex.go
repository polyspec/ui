package layout

import (
	"math"
	"sort"
	"strings"
)

// A container lays its items out from the start of each axis. When the axis runs the other way (right to left, row-reverse,
// wrap-reverse), the edges of all boxes are swapped before and the places are mirrored at the end. So no step below knows of it.

func (e edges) flip(f [2]bool) edges {
	for a := range e {
		if f[a] {
			e[a][0], e[a][1] = e[a][1], e[a][0]
		}
	}
	return e
}

type item struct {
	*Node
	frame
	auto           [2][2]bool // the margins that take free room
	base, innerMin float64    // the flex base size, and the least main size
	hypothetical   float64
	target         float64
	frozen         bool
	violation      float64
	firm           bool // the style alone gives the flex base size
	align          string
	own            pair    // the sizes of the style, without the ratio
	cross          float64 // the used cross size
	baseline       float64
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
	in                 input
	frame              // of the container
	main, over         int
	flip, reversed     [2]bool // mirrored at all, and mirrored by a "reverse" word
	inner              pair    // the content box, as far as it is known
	percent            pair    // the base of the percentages of the items
	gap                pair
	items              []*item
	lines              []*line
	wrap, definiteOver bool
}

func autos(e Edges, f [2]bool) (out [2][2]bool) {
	for a := range e {
		for s := range e[a] {
			out[a][s] = e[a][s].Unit == Auto
		}
		if f[a] {
			out[a][0], out[a][1] = out[a][1], out[a][0]
		}
	}
	return out
}

func (n *Node) flex(in input) output {
	c := &flexer{Node: n, in: in}
	var size pair
	c.frame, size = n.outer(in)
	size = n.fill(&c.frame, size)
	if known(size[X]) && known(size[Y]) && !in.final && !in.baseline {
		return output{size: size, baseline: unknown}
	}
	s := &n.Style
	if s.Direction == "column" || s.Direction == "column-reverse" {
		c.main = Y
	}
	c.over = 1 - c.main
	c.reversed[c.main] = s.Direction == "row-reverse" || s.Direction == "column-reverse"
	c.reversed[c.over] = s.Wrap == "wrap-reverse"
	c.wrap = s.Wrap == "wrap" || s.Wrap == "wrap-reverse"
	c.flip = c.reversed
	if s.RTL {
		c.flip[X] = !c.flip[X]
	}
	c.padding, c.border, c.gutter = c.padding.flip(c.flip), c.border.flip(c.flip), c.gutter.flip(c.flip)
	room := pair{}
	for a := range size {
		c.inner[a] = atLeast(size[a]-c.inset[a], 0)
		if room[a] = c.inner[a]; !known(room[a]) {
			if room[a] = in.room[a]; definite(room[a]) {
				room[a] = math.Max(0, atMost(room[a], c.max[a])-c.inset[a])
			} else if room[a] == maxContent && known(c.max[a]) {
				room[a] = maxContent
			}
		}
		c.gap[a] = orZero(s.Gap[a].of(orZero(n.base(&c.frame, in, size)[a])))
	}
	c.definiteOver = known(c.inner[c.over])
	c.percent = n.base(&c.frame, in, size)
	c.collect(room)
	c.breakLines(room)
	if !known(size[X]) && c.main == Y && definite(in.room[X]) {
		// A column fits its content into the room, and is never narrower than the least that the content needs.
		width := func(room float64) float64 {
			ask := in
			ask.room[X], ask.final, ask.baseline = room, false, false
			if in.loose[Y] {
				ask.known[Y] = unknown
			}
			return n.compute(ask).size[X]
		}
		if most := width(maxContent); most > in.room[X] {
			in.known[X] = math.Max(width(minContent), in.room[X])
		} else {
			in.known[X] = most
		}
		return n.compute(in)
	}
	if !known(size[c.main]) {
		content := c.contentMain(room)
		size[c.main] = atLeast(clamp(content+c.inset[c.main], c.min[c.main], c.max[c.main]), c.edge[c.main])
		if c.main == X {
			// With its width known, the box is laid out anew: percentages have a base now.
			in.known[X] = size[X]
			return n.compute(in)
		}
		c.inner[c.main] = math.Max(0, size[c.main]-c.inset[c.main])
		if s.Gap[c.main].Unit == Percent && c.main == X {
			c.gap[c.main] = s.Gap[c.main].of(c.inner[c.main])
		}
		if c.wrap && room[c.main] != c.inner[c.main] {
			room[c.main] = c.inner[c.main]
			c.breakLines(room)
		}
		if !known(size[c.over]) && s.Ratio > 0 && !in.content {
			size = n.fill(&c.frame, size)
			c.inner[c.over] = size[c.over] - c.inset[c.over]
		}
	}
	for _, l := range c.lines {
		c.flexible(l)
	}
	c.crossSizes(room)
	// The cross size of the container.
	total := c.gap[c.over] * float64(max(0, len(c.lines)-1))
	for _, l := range c.lines {
		if c.over == X && in.room[X] == minContent && !known(size[X]) {
			total = math.Max(total, l.cross) // the columns may flow out
			continue
		}
		total += l.cross
	}
	if !known(size[c.over]) {
		size[c.over] = atLeast(clamp(total+c.inset[c.over], c.min[c.over], c.max[c.over]), c.edge[c.over])
		c.inner[c.over] = math.Max(0, size[c.over]-c.inset[c.over])
		if s.Gap[c.over].Unit == Percent && c.over == X {
			old := c.gap[c.over]
			c.gap[c.over] = s.Gap[c.over].of(c.inner[c.over])
			total += (c.gap[c.over] - old) * float64(max(0, len(c.lines)-1))
		}
	}
	c.stretchLines(total)
	c.fitColumns()
	c.usedCross()
	if !in.final {
		if in.baseline {
			c.justify()
			c.alignItems()
			c.alignLines()
		}
		return output{size: size, baseline: c.firstBaseline(size)}
	}
	c.percent = n.base(&c.frame, in, size)
	c.justify()
	c.alignItems()
	c.alignLines()
	c.place(size)
	c.absolute(size)
	return output{size: size, baseline: c.firstBaseline(size)}
}

func (c *flexer) collect(room pair) {
	m, o := c.main, c.over
	definite := c.definiteOver && !(o == Y && c.in.loose[Y]) // a height that the content gave does not decide the base of an item
	for _, n := range c.Node.items() {
		if n.Style.Display == "none" || n.Style.Position == "absolute" || n.Style.Position == "fixed" {
			continue
		}
		i := &item{Node: n, frame: box(n, c.percent, room), auto: autos(n.Style.Margin, c.flip), align: n.Style.AlignSelf}
		i.own = i.size
		i.size = n.fill(&i.frame, i.size)
		i.margin, i.padding, i.border = i.margin.flip(c.flip), i.padding.flip(c.flip), i.border.flip(c.flip)
		if i.align == "" || i.align == "auto" {
			i.align = c.Style.AlignItems
		}
		i.align = c.selfWord(n, i.align, o, "stretch")
		if n.Style.Ratio > 0 && c.stretches(i) {
			plain := plain(n, c.percent)
			i.min[o], i.max[o] = plain.min[o], plain.max[o]
			if definite {
				i.min, i.max = plain.min, plain.max
			}
		}
		c.items = append(c.items, i)
	}
	sort.SliceStable(c.items, func(a, b int) bool { return c.items[a].Style.Order < c.items[b].Style.Order })
	for _, i := range c.items {
		s := &i.Style
		// An item that stretches over a definite container has a definite cross size.
		over := i.size[o]
		if definite && !c.wrap && c.stretches(i) {
			over = c.inner[o] - i.margin.sum()[o]
		}
		over = clamp(over, i.min[o], i.max[o])
		if m == Y && !known(over) {
			// The height of a content needs its width.
			fit := input{known: pair{unknown, unknown}, parent: c.percent, room: pair{c.childRoom(room[X], i, X), maxContent}}
			over = clamp(i.Node.compute(fit).size[X], i.min[X], i.max[X])
		}
		basis, word := s.Basis.of(c.percent[m]), s.Basis.Unit
		if m == X && word == Percent && !known(basis) {
			word = Auto // of a width that the content decides
		}
		i.firm = known(basis) || known(i.own[m]) && word <= Auto
		if known(basis) {
			if s.ContentBox {
				basis += i.edge[m]
			}
			basis = atLeast(basis, i.edge[m])
		} else if word <= Auto {
			if basis = i.own[m]; !known(basis) && !c.stretches(i) {
				basis = i.size[m]
			}
		}
		if u := s.Basis.Unit; u >= MinContent && u <= Stretch && (m == X || u == Stretch) {
			basis = atLeast(i.word(u, m, roomOr(room[m], c.percent[m])-i.margin.sum()[m]), i.edge[m])
		}
		if !known(basis) && s.Ratio > 0 {
			basis = i.ratio(&i.frame, o, over)
		}
		want := input{parent: c.percent, content: true}
		want.known[m], want.known[o] = unknown, over
		want.room[o] = c.childRoom(room[o], i, o)
		if !known(basis) {
			want.room[m] = maxContent
			if room[m] == minContent {
				want.room[m] = minContent
			}
			basis = i.contentSize(want, m)
		}
		i.base = basis
		// The automatic least size is the one of the content, and no more than the size that the style gives.
		i.innerMin = i.min[m]
		if !known(i.innerMin) {
			if hides(s.Overflow[m]) || hides(s.Overflow[o]) {
				i.innerMin = 0
			} else {
				want.room[m] = minContent
				least := i.contentSize(want, m)
				if s.Ratio > 0 && !known(i.size[m]) && known(over) {
					least = math.Max(least, i.ratio(&i.frame, o, over))
				}
				least = atMost(atMost(least, i.size[m]), i.max[m])
				i.innerMin = least
			}
		}
		i.innerMin = atLeast(i.innerMin, i.edge[m])
		i.hypothetical = clamp(i.base, i.innerMin, i.max[m])
	}
}

func hides(overflow string) bool {
	return overflow == "hidden" || overflow == "scroll" || overflow == "auto"
}

// contentSize measures an item by its content: its own main size does not count, the limits of its cross size do.
func (n *Node) scrolls() bool { return hides(n.Style.Overflow[X]) || hides(n.Style.Overflow[Y]) }

func (i *item) contentSize(in input, axis int) float64 {
	over := 1 - axis
	in.room[over] = clamp(in.room[over], i.min[over], i.max[over])
	return i.Node.compute(in).size[axis]
}

func (c *flexer) childRoom(room float64, i *item, axis int) float64 {
	if !definite(room) {
		return room
	}
	return math.Max(0, room-i.margin.sum()[axis])
}

func (c *flexer) stretches(i *item) bool {
	o := c.over
	return i.align == "stretch" && i.Style.Size[o].Unit <= Auto && !i.auto[o][0] && !i.auto[o][1] && !known(i.own[o])
}

// selfWord is word for an item, whose own writing may run the other way.
func (c *flexer) selfWord(n *Node, w string, axis int, normal string) string {
	if axis == X && n.Style.RTL != c.Style.RTL {
		safe, rest := safely(w)
		switch rest {
		case "self-start":
			rest = "end"
		case "self-end":
			rest = "start"
		}
		w = safe + rest
	}
	return c.word(w, axis, normal)
}

func safely(w string) (prefix, word string) {
	if rest, ok := strings.CutPrefix(w, "safe "); ok {
		return "safe ", rest
	}
	return "", strings.TrimPrefix(w, "unsafe ")
}

// word gives the place along an axis: "start" and "end" are those of the axis as the steps below see it.
func (c *flexer) word(w string, axis int, normal string) string {
	start, end := "start", "end"
	if c.reversed[axis] {
		start, end = end, start
	}
	left, right := "start", "end"
	if c.flip[X] {
		left, right = right, left
	}
	safe, w := safely(w)
	if safe != "" {
		return safe + c.word(w, axis, normal)
	}
	switch w {
	case "", "normal", "auto":
		return normal
	case "flex-start":
		return "start"
	case "flex-end":
		return "end"
	case "start", "self-start":
		return start
	case "end", "self-end":
		return end
	case "left":
		if axis == X {
			return left
		}
		return start
	case "right":
		if axis == X {
			return right
		}
		return start
	}
	return w
}

func (c *flexer) breakLines(room pair) {
	m := c.main
	c.lines = nil
	limit := room[m]
	if m == Y && !known(c.inner[Y]) {
		most := c.max[Y]
		if c.in.content {
			own := plain(c.Node, c.in.parent)
			most = clamp(or(own.size[Y], own.max[Y]), own.min[Y], own.max[Y])
		}
		limit = or(most-c.inset[Y], maxContent) // the room never breaks a column, its own limit does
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

const epsilon = 1e-6

// contentMain gives the main size of a container that its content decides.
func (c *flexer) contentMain(room pair) float64 {
	m := c.main
	if m == Y {
		longest := 0.0
		for _, l := range c.lines {
			sum := c.gap[m] * float64(max(0, len(l.items)-1))
			for _, i := range l.items {
				sum += i.hypothetical + i.margin.sum()[m]
			}
			longest = math.Max(longest, sum)
		}
		return longest
	}
	if !definite(room[m]) {
		return c.contentWidth(room)
	}
	// The box fits its content into the room, and is never narrower than the least that the content needs.
	under := room
	under[m] = maxContent
	most := c.contentWidth(under)
	if most <= room[m] {
		return most
	}
	under[m] = minContent
	return math.Max(c.contentWidth(under), room[m])
}

func (c *flexer) contentWidth(room pair) float64 {
	o := c.over
	sum, widest := c.gap[X]*float64(max(0, len(c.items)-1)), 0.0
	for _, i := range c.items {
		want := input{known: pair{unknown, unknown}, parent: c.percent, room: room}
		want.room[o] = c.childRoom(room[o], i, o)
		if c.definiteOver && !c.wrap && c.stretches(i) {
			want.known[o] = clamp(c.inner[o]-i.margin.sum()[o], i.min[o], i.max[o])
			want.loose[o] = true // it breaks no columns yet
		}
		size := i.Node.compute(want).size[X]
		low, high := i.innerMin, i.max[X]
		if i.Style.Shrink == 0 && (room[X] != minContent || i.firm) {
			low = math.Max(low, i.hypothetical)
		}
		if i.Style.Grow == 0 && i.firm {
			high = atMost(i.base, high) // an item that does not grow stays at its base
		}
		size = clamp(size, low, high) + i.margin.sum()[X]
		sum += size
		want.room[X] = minContent
		least := clamp(i.Node.compute(want).size[X], i.innerMin, i.max[X]) // where lines break, the base of an item does not count
		widest = math.Max(widest, least+i.margin.sum()[X])
	}
	if c.wrap {
		if room[X] == minContent {
			return widest
		}
		return math.Max(sum, widest) // no box is narrower than its widest item
	}
	return sum
}

// flexible gives every item of a line its main size.
func (c *flexer) flexible(l *line) {
	m := c.main
	gaps := c.gap[m] * float64(max(0, len(l.items)-1))
	sum := gaps
	for _, i := range l.items {
		sum += i.hypothetical + i.margin.sum()[m]
	}
	grow := sum < c.inner[m]
	for _, i := range l.items {
		factor := i.Style.Shrink
		if grow {
			factor = i.Style.Grow
		}
		i.target = i.base
		i.frozen = false
		if factor == 0 || (grow && i.base > i.hypothetical) || (!grow && i.base < i.hypothetical) {
			i.frozen, i.target = true, i.hypothetical
		}
	}
	free := func() float64 {
		left := c.inner[m] - gaps
		for _, i := range l.items {
			left -= i.margin.sum()[m]
			if i.frozen {
				left -= i.target
			} else {
				left -= i.base
			}
		}
		return left
	}
	initial := free()
	for {
		factors, scaled, open := 0.0, 0.0, 0
		for _, i := range l.items {
			if !i.frozen {
				open++
				if grow {
					factors += i.Style.Grow
				} else {
					factors += i.Style.Shrink
					scaled += i.Style.Shrink * (i.base - i.edge[m])
				}
			}
		}
		if open == 0 {
			return
		}
		left := free()
		if factors < 1 && math.Abs(initial*factors) < math.Abs(left) {
			left = initial * factors
		}
		left = unit(left)
		total := 0.0
		// Each item takes its part of what the ones after it have left, so that the rounded parts add up to the whole.
		for k := len(l.items) - 1; k >= 0; k-- {
			i := l.items[k]
			if i.frozen {
				continue
			}
			i.target = i.base
			weight, all := i.Style.Grow, &factors
			if !grow {
				weight, all = i.Style.Shrink*(i.base-i.edge[m]), &scaled
			}
			if *all > 0 {
				part := nearest(left * weight / *all)
				i.target += part
				left -= part
				*all -= weight
			}
			size := math.Max(clamp(i.target, i.innerMin, i.max[m]), i.edge[m])
			i.violation = size - i.target
			i.target = size
			total += i.violation
		}
		for _, i := range l.items {
			if !i.frozen && (total == 0 || (total > 0 && i.violation > 0) || (total < 0 && i.violation < 0)) {
				i.frozen = true
			}
		}
	}
}

func (c *flexer) crossSizes(room pair) {
	m, o := c.main, c.over
	for _, l := range c.lines {
		above, below := math.Inf(-1), math.Inf(-1)
		for _, i := range l.items {
			want := input{parent: c.percent, room: room}
			want.known[m], want.known[o] = i.target, i.size[o]
			want.room[m], want.room[o] = i.target, c.childRoom(room[o], i, o)
			want.loose[m] = !known(c.percent[m]) && !i.firm
			if i.Style.Ratio > 0 && !known(i.own[o]) {
				want.known[o] = i.ratio(&i.frame, m, i.target)
			}
			if c.definiteOver && !c.wrap && c.stretches(i) {
				want.known[o] = c.inner[o] - i.margin.sum()[o]
			}
			want.known[o] = clamp(want.known[o], i.min[o], i.max[o])
			want.known[o] = atLeast(want.known[o], i.edge[o])
			want.baseline = c.in.baseline || c.in.final || c.aligned(i)
			out := i.Node.compute(want)
			i.cross = atLeast(clamp(out.size[o], i.min[o], i.max[o]), i.edge[o])
			i.baseline = or(out.baseline, out.size[Y])
			if o == Y && c.flip[Y] {
				i.baseline = i.cross - i.baseline // from the start of the axis, as every place here
			}
			// What a column aligns is the left edge of its items.
			if i.line = i.baseline; o == X {
				if i.line = 0; c.flip[X] {
					i.line = i.cross
				}
			}
			if c.aligned(i) {
				above = math.Max(above, i.line+i.margin[o][0])
				below = math.Max(below, i.cross-i.line+i.margin[o][1])
			}
			if !c.aligned(i) || o == X && !c.wrap {
				l.cross = math.Max(l.cross, i.cross+i.margin.sum()[o])
			}
		}
		l.baseline = above
		if o == Y || c.wrap {
			l.cross = math.Max(l.cross, above+below) // a line without a baseline adds nothing
		}
	}
	if !c.wrap {
		l := c.lines[0]
		if c.definiteOver {
			l.cross = c.inner[o]
		} else {
			l.cross = math.Max(0, clamp(l.cross, c.min[o]-c.inset[o], c.max[o]-c.inset[o]))
		}
	}
}

// aligned says whether an item stands on the baseline of its line.
func (c *flexer) aligned(i *item) bool {
	return i.align == "baseline" && !i.auto[c.over][0] && !i.auto[c.over][1]
}

func (c *flexer) stretchLines(total float64) {
	o := c.over
	if !c.wrap || c.word(c.Style.AlignContent, o, "stretch") != "stretch" || len(c.lines) == 0 {
		return
	}
	if left := c.inner[o] - total; left > 0 {
		part, given := left/float64(len(c.lines)), 0.0
		for k := range c.lines {
			l := c.lines[k]
			if c.reversed[o] {
				l = c.lines[len(c.lines)-1-k]
			}
			sum := nearest(part * float64(k+1))
			l.cross += sum - given
			given = sum
		}
	}
}

// fitColumns lets the items of a column be as wide as their column, which its widest item has decided.
func (c *flexer) fitColumns() {
	if c.main != Y || !c.wrap {
		return
	}
	for _, l := range c.lines {
		for _, i := range l.items {
			room := l.cross - i.margin.sum()[X]
			if c.stretches(i) || known(i.size[X]) || i.cross >= room {
				continue
			}
			fit := i.Node.compute(input{known: pair{unknown, i.target}, parent: c.percent, room: pair{room, i.target}})
			i.cross = atLeast(clamp(fit.size[X], i.min[X], i.max[X]), i.edge[X])
			if c.flip[X] {
				i.line = i.cross
			}
		}
	}
}

func (c *flexer) usedCross() {
	o := c.over
	for _, l := range c.lines {
		for _, i := range l.items {
			if c.stretches(i) {
				i.cross = atLeast(clamp(l.cross-i.margin.sum()[o], i.min[o], i.max[o]), i.edge[o])
			}
		}
	}
}

// unit cuts a length to the 64th part of a pixel, as browsers do with every length.
func unit(v float64) float64 { return math.Trunc(v*64) / 64 }

// down does so towards the start, also before it.
func down(v float64) float64 { return math.Floor(v*64) / 64 }

// nearest rounds to such a part.
func nearest(v float64) float64 { return math.Round(v*64) / 64 }

// spread gives the place of the first of n parts, and the room between two of them besides the gap. That
// room is exact: what it adds up to is rounded at every part.
func spread(word string, free float64, n int) (first, between float64) {
	if free < 0 {
		switch word {
		case "space-between", "stretch":
			word = "start"
		case "space-around", "space-evenly":
			word = "start"
		}
	}
	switch word {
	case "end":
		return free, 0
	case "center":
		return unit(free / 2), 0
	case "space-between":
		if n > 1 {
			return 0, free / float64(n-1)
		}
	case "space-around":
		if n > 0 {
			return unit(free / float64(n) / 2), free / float64(n)
		}
	case "space-evenly":
		return unit(free / float64(n+1)), free / float64(n+1)
	}
	return 0, 0
}

// spread is the one of a container: what does not fit stays at the start of the writing when the word is a safe one.
func (c *flexer) spread(word string, axis int, free float64, n int) (first, between float64) {
	safe, word := safely(word)
	if free < 0 && (safe != "" || word == "space-around" || word == "space-evenly") {
		if c.reversed[axis] {
			return free, 0
		}
		return 0, 0
	}
	return spread(word, free, n)
}

// shares gives what spread adds to the place of each of n parts. Rounding starts at the start of the writing, also when the axis
// runs the other way.
func (c *flexer) shares(word string, axis int, free float64, n int) func(k int) float64 {
	first, between := c.spread(word, axis, free, n)
	if _, plain := safely(word); !c.reversed[axis] || between == 0 && (plain != "center" || first == 0) {
		return func(k int) float64 { return first + nearest(between*float64(k)) }
	}
	return func(k int) float64 { return free - first - nearest(between*float64(n-1-k)) }
}

func (c *flexer) justify() {
	m := c.main
	for _, l := range c.lines {
		free, count := c.inner[m]-c.gap[m]*float64(max(0, len(l.items)-1)), 0
		for _, i := range l.items {
			free -= i.target + i.margin.sum()[m]
			for _, auto := range i.auto[m] {
				if auto {
					count++
				}
			}
		}
		if free > 0 && count > 0 {
			for _, i := range l.items {
				for s, auto := range i.auto[m] {
					if auto {
						i.margin[m][s] = unit(free / float64(count))
					}
				}
			}
			free = 0
		}
		word := c.word(c.Style.JustifyContent, m, "start")
		at, share := 0.0, c.shares(word, m, free, len(l.items))
		for k, i := range l.items {
			i.at[m] = at + share(k) + i.margin[m][0]
			at += i.target + i.margin.sum()[m] + c.gap[m]
		}
	}
}

func (c *flexer) alignItems() {
	o := c.over
	for _, l := range c.lines {
		for _, i := range l.items {
			free := l.cross - i.cross - i.margin.sum()[o]
			a, b := i.auto[o][0], i.auto[o][1]
			at := i.margin[o][0]
			switch {
			case a && b && free > 0:
				at += unit(free / 2)
			case a && free > 0:
				at += free
			case a || b:
			case c.aligned(i):
				at = l.baseline - i.line
			default:
				at += c.shares(i.align, o, free, 1)(0)
			}
			i.at[o] = at
		}
	}
}

func (c *flexer) alignLines() {
	o := c.over
	if !c.wrap {
		return
	}
	free := c.inner[o] - c.gap[o]*float64(max(0, len(c.lines)-1))
	for _, l := range c.lines {
		free -= l.cross
	}
	at, share := 0.0, c.shares(c.word(c.Style.AlignContent, o, "stretch"), o, free, len(c.lines))
	for k, l := range c.lines {
		l.at = at + share(k)
		at += l.cross + c.gap[o]
	}
}

// used gives the input of an item that has its final size.
func (c *flexer) used(i *item) input {
	m, o := c.main, c.over
	in := input{parent: c.percent, final: true}
	in.known[m], in.known[o] = i.target, i.cross
	in.room = in.known
	in.loose[m] = !known(c.percent[m]) && !i.firm
	in.loose[o] = !c.stretches(i) && !known(i.size[o])
	return in
}

func (c *flexer) place(size pair) {
	o := c.over
	for _, l := range c.lines {
		for _, i := range l.items {
			in := c.used(i)
			i.Node.compute(in)
			at := i.at
			at[o] += l.at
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
}

func (n *Node) set(at, size pair) { n.X, n.Y, n.Width, n.Height = at[X], at[Y], size[X], size[Y] }

// shift moves a relative box by its insets.
func (n *Node) shift(parent pair, rtl bool) {
	if n.Style.Position != "relative" {
		return
	}
	move := func(axis int, backwards bool) float64 {
		first, second := n.Style.Inset[axis][0].of(parent[axis]), n.Style.Inset[axis][1].of(parent[axis])
		if known(first) && !(backwards && known(second)) {
			return first
		}
		return -orZero(second)
	}
	n.X += move(X, rtl)
	n.Y += move(Y, false)
}

func (c *flexer) firstBaseline(size pair) float64 {
	if len(c.lines) == 0 || len(c.lines[0].items) == 0 {
		return unknown
	}
	// The line and the item that stand first in the box, which a reversed axis puts last.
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
	in.final, in.baseline = false, true
	first := or(pick.Node.compute(in).baseline, in.known[Y])
	top := pick.at[Y] + c.border[Y][0] + c.padding[Y][0] + c.gutter[Y][0]
	if c.main == X {
		top += l.at
	}
	if c.flip[Y] {
		top = size[Y] - top - in.known[Y]
	}
	return top + first
}

// absolute lays out the children that take no room.
func (c *flexer) absolute(size pair) {
	area := pair{}
	for a := range area {
		area[a] = size[a] - c.border.sum()[a] - c.gutter.sum()[a]
	}
	for _, n := range c.Children {
		if n.Style.Display == "none" {
			n.hide()
			continue
		}
		if n.Style.Position != "absolute" && n.Style.Position != "fixed" {
			continue
		}
		self := n.Style.AlignSelf
		if self == "" || self == "auto" {
			self = c.Style.AlignItems
		}
		words := [2]string{}
		words[c.main], words[c.over] = c.word(c.Style.JustifyContent, c.main, "start"), c.selfWord(n, self, c.over, "start")
		n.absolute(area, [2][2]float64{{0, area[X]}, {0, area[Y]}}, c.flip, c.Style.RTL, c.scrolls(), func(a int) (float64, string) {
			// Without insets the box stands where it would stand alone in the content box.
			safe, word := safely(words[a])
			switch word {
			case "stretch", "space-between":
				word = "start"
			case "baseline":
				word = c.word("start", a, "")
			case "space-around", "space-evenly":
				word = "center"
			}
			if a == c.over && safe != "" {
				word = safe + word
			}
			return anchor(word, c.padding[a][0], area[a]-c.padding[a][1], c.reversed[a])
		}, func(a int, at, length float64) float64 {
			at += c.border[a][0] + c.gutter[a][0]
			if c.flip[a] {
				return size[a] - at - length
			}
			return at
		})
	}
}

// anchor gives the point of a range that an alignment names. The word "middle" is the center of an axis that runs backwards, where
// rounding starts at the other side.
func anchor(word string, from, to float64, backwards bool) (float64, string) {
	switch safe, rest := safely(word); rest {
	case "end":
		return to, word
	case "center":
		if backwards {
			word = safe + "middle"
		}
		return (from + to) / 2, word
	}
	return from, word
}

// absolute lays out a box in an area. Without insets it stands at the static point, with its start, center or end; physical gives
// the place in the parent. whole is the box of the parent as seen from the area, which is the same except in a grid.
func (n *Node) absolute(area pair, whole [2][2]float64, flip [2]bool, rtl, scrolls bool, static func(axis int) (at float64, word string), physical func(axis int, at, length float64) float64) {
	auto := autos(n.Style.Margin, flip)
	var inset [2][2]float64
	for a := range inset {
		for s := range inset[a] {
			inset[a][s] = n.Style.Inset[a][s].of(area[a])
		}
	}
	rest := pair{}
	for a := range rest {
		rest[a] = area[a] - orZero(inset[a][0]) - orZero(inset[a][1])
	}
	for a := range rest {
		if !known(inset[a][0]) && !known(inset[a][1]) {
			// The room runs from the static point to the edge, or to both sides of it.
			at, word := static(a)
			switch _, word := safely(word); word {
			case "end":
				rest[a] = at
			case "center", "middle":
				rest[a] = 2 * down(math.Min(at, area[a]-at))
			default:
				rest[a] = area[a] - at
			}
		}
	}
	f := box(n, area, rest)
	f.size = n.fill(&f, f.size)
	margin := f.margin.flip(flip)
	inset = edges(inset).flip(flip)
	// A box that is aligned by itself does not stretch between its insets.
	self := [2]string{n.Style.JustifySelf, n.Style.AlignSelf}
	for a := range self {
		if self[a] = gridWord(self[a], a, rtl, n.Style.RTL); self[a] == "normal" || self[a] == "stretch" {
			self[a] = ""
		}
	}
	var size pair
	for a := range size {
		size[a] = clamp(f.size[a], f.min[a], f.max[a])
	}
	for a := range size {
		if !known(size[a]) && known(inset[a][0]) && known(inset[a][1]) && self[a] == "" {
			if a == Y && n.Style.Ratio > 0 && known(size[X]) {
				continue
			}
			size[a] = clamp(math.Max(0, math.Max(0, area[a]-inset[a][0]-inset[a][1])-margin[a][0]-margin[a][1]), f.min[a], f.max[a])
			size = n.fill(&f, size)
		}
	}
	for a := range size {
		size[a] = atLeast(clamp(size[a], f.min[a], f.max[a]), f.edge[a])
	}
	in := input{known: size, parent: area}
	for a := range in.room {
		in.room[a] = math.Max(0, rest[a]-margin[a][0]-margin[a][1])
	}
	firm := known(size[Y])
	if !known(size[X]) || !known(size[Y]) {
		out := n.compute(in)
		for a := range size {
			if !known(size[a]) {
				size[a] = atLeast(clamp(out.size[a], f.min[a], f.max[a]), f.edge[a])
			}
		}
	}
	in.known, in.final = size, true
	in.loose[Y] = !firm
	n.compute(in)
	var at pair
	for a := range at {
		free := area[a] - size[a] - margin[a][0] - margin[a][1]
		first, second := inset[a][0], inset[a][1]
		switch {
		case known(first) && known(second):
			if back := a == X && rtl; flip[a] != back && area[a] < first+second {
				first = area[a] - second // insets that leave no room leave the point of the first one in the writing
			}
			free = math.Max(0, area[a]-first-second) - size[a] - margin[a][0] - margin[a][1]
			switch {
			case self[a] != "" && !auto[a][0] && !auto[a][1]:
				word := self[a]
				if _, w := safely(word); flip[a] != (a == X && rtl) && (w == "start" || w == "end" || w == "baseline") {
					if w == "end" {
						word = "start"
					} else {
						word = "end"
					}
				}
				at[a] = inArea(word, free, [2]bool{}, 0)
			case auto[a][0] && auto[a][1] && free > 0:
				margin[a][0] = unit(free / 2)
			case auto[a][0] && !auto[a][1]:
				margin[a][0] = free
			case !auto[a][0] && !auto[a][1]:
				if a == X && flip[X] != rtl || a == Y && flip[Y] {
					at[a] = free // too many values: the end of the axis gives way, which is the start of the writing
				}
			}
			at[a] += first + margin[a][0]
			if aligned := []string{n.Style.JustifySelf, n.Style.AlignSelf}[a]; aligned != "" && aligned != "auto" && aligned != "normal" && !strings.HasPrefix(aligned, "unsafe") && free < 0 && !auto[a][0] && !auto[a][1] {
				// What does not fit between the insets moves into the area, as far as it can.
				length := size[a] + margin[a][0] + margin[a][1]
				from, low, high := at[a]-margin[a][0], first, area[a]-second
				start, end := whole[a][0], whole[a][1]
				turned := flip[a] != (a == X && rtl)
				if turned { // the start of the writing is at the far end
					from, low, high = area[a]-from-length, second, area[a]-first
					start, end = area[a]-end, area[a]-start
				}
				if !scrolls { // what scrolls has no end
					from = math.Min(from, math.Max(end, math.Max(low, high))-length)
				}
				if from = math.Max(from, math.Min(start, low)); turned {
					from = area[a] - from - length
				}
				at[a] = from + margin[a][0]
			}
		case known(first):
			at[a] = first + margin[a][0]
		case known(second):
			at[a] = area[a] - second - margin[a][1] - size[a]
		default:
			point, word := static(a)
			at[a] = point + margin[a][0]
			length := size[a] + margin[a][0] + margin[a][1]
			safe, word := safely(word)
			switch word {
			case "end":
				at[a] -= length
			case "center":
				at[a] = down(at[a] - length/2)
			case "middle":
				at[a] = -down(length/2 - at[a])
			}
			if safe != "" && at[a] < margin[a][0] {
				at[a] = margin[a][0]
			}
		}
		at[a] = physical(a, at[a], size[a])
	}
	n.set(at, size)
}
