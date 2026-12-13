package layout

import (
	"math"
	"sort"
)

// sizing finds the sizes of the tracks of one axis, by the steps that CSS gives for it.
type sizing struct {
	*gridder
	list       []track
	axis, over int
	between    float64 // the gap
	space      float64 // the size of the content box, or what it is sized under: maxContent or minContent
	base       float64 // of percentages
}

func (z *sizing) resolve(l Length) Length {
	if l.Unit == Percent && !known(z.base) {
		return Length{Unit: Auto}
	}
	return l
}

func (z *sizing) run() {
	for i := range z.list {
		t := &z.list[i]
		t.low, t.high = z.resolve(t.low), z.resolve(t.high)
		t.base, t.limit, t.unbounded = 0, maxContent, false
		if t.empty {
			t.limit = 0
			continue
		}
		t.base = orZero(t.low.of(z.base))
		if v := t.high.of(z.base); known(v) {
			t.limit = math.Max(v, t.base)
		}
	}
	z.content()
	z.maximize()
	z.flex()
	z.stretch()
}

// tracksOf gives the tracks of an item that have room, and gaps the room between some tracks.
func (z *sizing) tracksOf(c *cell) []*track {
	out := make([]*track, 0, c.span[z.axis])
	for i := c.from[z.axis]; i < c.from[z.axis]+c.span[z.axis]; i++ {
		if !z.list[i].empty {
			out = append(out, &z.list[i])
		}
	}
	return out
}

func (z *sizing) gaps(tracks []*track) float64 { return z.between * float64(max(0, len(tracks)-1)) }

// open gives all tracks that have room.
func (z *sizing) open() (out []*track) {
	for i := range z.list {
		if !z.list[i].empty {
			out = append(out, &z.list[i])
		}
	}
	return out
}

func (z *sizing) left(tracks []*track) float64 {
	left := z.space - z.gaps(tracks)
	for _, t := range tracks {
		left -= t.base
	}
	return left
}

// content grows the tracks that their items decide, first by the items of one track, then by those of two, and so on. The items
// that cross a flexible track come last and together.
func (z *sizing) content() {
	groups := map[int][]*cell{}
	var flexible []*cell
	for _, c := range z.cells {
		spans, flex := false, false
		for _, t := range z.tracksOf(c) {
			spans = spans || t.intrinsic()
			flex = flex || t.flexible()
		}
		if flex {
			flexible = append(flexible, c)
		} else if spans {
			groups[c.span[z.axis]] = append(groups[c.span[z.axis]], c)
		}
	}
	sizes := make([]int, 0, len(groups))
	for n := range groups {
		sizes = append(sizes, n)
	}
	sort.Ints(sizes)
	for _, n := range sizes {
		z.group(groups[n], false)
	}
	z.group(flexible, true)
	for i := range z.list {
		if t := &z.list[i]; t.limit == maxContent && !t.flexible() && intrinsic(t.high) {
			t.limit = t.base
		}
	}
}

// want is what an item asks of its tracks.
type want struct {
	*cell
	least, low, high float64 // the smallest size, and the sizes of the content
	tracks           []*track
}

// growth is one step of the sizing: a size of each item is given to the tracks of one kind.
type growth struct {
	size   func(w *want) float64
	into   func(t *track) bool // the tracks that grow
	beyond func(t *track) bool // the tracks that take what is left when all have their limit
	limits bool                // the limits grow, and not the bases
}

func lowIntrinsic(t *track) bool  { return intrinsic(t.low) }
func highIntrinsic(t *track) bool { return intrinsic(t.high) }
func highContent(t *track) bool   { return intrinsic(t.high) || t.fit.Unit != Unset }
func highMax(t *track) bool       { return t.high.Unit <= Auto || t.high.Unit == MaxContent }
func lowMax(t *track) bool        { return t.low.Unit == MaxContent }
func lowWords(t *track) bool      { return t.low.Unit == MinContent || t.low.Unit == MaxContent }
func lowLimited(t *track) bool    { return t.lowAuto() && t.high.Unit != MinContent || lowMax(t) }

func least(w *want) float64 { return w.least }
func low(w *want) float64   { return w.low }
func high(w *want) float64  { return w.high }

// The steps of CSS Grid 12.5, in their order. limited stands only where the parent asks for the widest content, and
// for items of one track.
var baseSteps = []growth{{size: least, into: lowIntrinsic, beyond: highContent}, {size: low, into: lowWords, beyond: highContent}}
var limitSteps = []growth{{size: low, into: highIntrinsic, limits: true}, {size: high, into: highMax, limits: true}}

func (z *sizing) group(items []*cell, flex bool) {
	if len(items) == 0 {
		return
	}
	wants := make([]*want, len(items))
	for i, c := range items {
		wants[i] = &want{c, z.least(c), z.measure(c, minContent), z.measure(c, maxContent), z.tracksOf(c)}
	}
	for _, s := range baseSteps {
		z.grow(wants, s, flex)
	}
	if z.axis == X && z.space == maxContent && items[0].span[X] == 1 {
		z.grow(wants, growth{size: z.limited, into: lowLimited, beyond: highMax}, flex)
	}
	z.grow(wants, growth{size: high, into: lowMax, beyond: highMax}, flex)
	for i := range z.list {
		z.list[i].limit = math.Max(z.list[i].limit, z.list[i].base)
	}
	if flex {
		return
	}
	endless := make([]bool, len(z.list))
	for i := range z.list {
		endless[i] = z.list[i].limit == maxContent && intrinsic(z.list[i].high)
	}
	z.grow(wants, limitSteps[0], false)
	for i := range z.list {
		z.list[i].unbounded = endless[i] && z.list[i].limit != maxContent
	}
	z.grow(wants, limitSteps[1], false)
	for i := range z.list {
		z.list[i].unbounded = false
	}
}

// limited gives the size of the content of an item, and no more than its tracks can hold.
func (z *sizing) limited(w *want) float64 {
	room := z.gaps(w.tracks)
	for _, t := range w.tracks {
		room += or(t.fit.of(z.base), t.high.of(z.base)) // not known as soon as one has no limit
	}
	if !known(room) {
		return w.high
	}
	return math.Max(math.Min(w.high, room), w.least)
}

// grow does one step for all items of a group: each track keeps the largest growth that one of them plans for it.
func (z *sizing) grow(wants []*want, s growth, flex bool) {
	planned := map[*track]float64{}
	for _, w := range wants {
		space := s.size(w) - z.gaps(w.tracks)
		var into []*track
		for _, t := range w.tracks {
			if s.limits && t.limit != maxContent {
				space -= t.limit
			} else {
				space -= t.base
			}
			if s.into(t) && (!flex || t.flexible()) {
				into = append(into, t)
			}
		}
		for i, extra := range z.distribute(positive(space), into, s, flex) {
			planned[into[i]] = math.Max(planned[into[i]], extra)
		}
	}
	for t, extra := range planned {
		switch {
		case !s.limits:
			t.base += extra
		case t.limit == maxContent:
			t.limit = t.base + extra
		default:
			t.limit += extra
		}
	}
}

// distribute shares the room that an item lacks among tracks: by their factors when they are flexible, and else equally up to
// their limits, and then beyond.
func (z *sizing) distribute(space float64, into []*track, s growth, flex bool) []float64 {
	if flex {
		return byFactor(space, into)
	}
	rooms, all := make([]float64, len(into)), make([]int, len(into))
	for i, t := range into {
		rooms[i], all[i] = z.roomOf(t, s.limits), i
	}
	extra, left := equally(space, rooms, all)
	if left <= epsilon {
		return extra
	}
	var beyond []int
	for i, t := range into {
		if s.limits || s.beyond(t) {
			beyond = append(beyond, i)
		}
	}
	if len(beyond) == 0 {
		beyond = all
	}
	for i, t := range into {
		rooms[i] = maxContent
		if most := t.fit.of(z.base); s.limits && known(most) {
			now := t.limit
			if now == maxContent {
				now = t.base
			}
			rooms[i] = positive(most - now - extra[i]) // fit-content() holds here too
		}
	}
	more, _ := equally(left, rooms, beyond)
	for i := range extra {
		extra[i] += more[i]
	}
	return extra
}

// roomOf gives how far a track may grow.
func (z *sizing) roomOf(t *track, limits bool) float64 {
	most := t.fit.of(z.base)
	switch {
	case !limits:
		return positive(t.limit - t.base)
	case t.limit != maxContent && !t.unbounded:
		return 0
	case !known(most):
		return maxContent
	case t.limit == maxContent:
		return positive(most - t.base)
	}
	return positive(math.Max(most, t.base) - t.limit)
}

// byFactor gives each track its part of what the ones before it have left.
func byFactor(space float64, tracks []*track) []float64 {
	extra, sum := make([]float64, len(tracks)), 0.0
	for _, t := range tracks {
		sum += t.high.Value
	}
	for i, t := range tracks {
		if sum > 0 {
			extra[i] = unit(space * t.high.Value / sum)
			sum -= t.high.Value
		} else {
			extra[i] = unit(space / float64(len(tracks)-i))
		}
		space -= extra[i]
	}
	return extra
}

// equally shares a space among some of the rooms. The smallest come first, and each takes its part of what the ones before it have
// left, so that the rounded parts add up to the whole.
func equally(space float64, rooms []float64, among []int) (extra []float64, left float64) {
	extra = make([]float64, len(rooms))
	order := append([]int{}, among...)
	sort.SliceStable(order, func(a, b int) bool { return rooms[order[a]] < rooms[order[b]] })
	for k, i := range order {
		extra[i] = math.Min(unit(space/float64(len(order)-k)), rooms[i])
		space -= extra[i]
	}
	return extra, space
}

// maximize gives the tracks the room that is left, up to their limits.
func (z *sizing) maximize() {
	var tracks []*track
	var rooms []float64
	var all []int
	for _, t := range z.open() {
		if !t.flexible() && t.limit > t.base+epsilon && (t.limit != maxContent || definite(z.space)) {
			tracks, rooms, all = append(tracks, t), append(rooms, t.limit-t.base), append(all, len(all))
		}
	}
	space := z.space
	if definite(space) {
		space = z.left(z.open())
	}
	if space <= epsilon {
		return
	}
	extra, _ := equally(space, rooms, all)
	for i, t := range tracks {
		t.base += extra[i]
	}
}

// stretch gives what is still left to the automatic tracks.
func (z *sizing) stretch() {
	if !z.spread(z.axis).fills() || !definite(z.space) {
		return
	}
	var tracks []*track
	for _, t := range z.open() {
		if t.stretches() {
			tracks = append(tracks, t)
		}
	}
	free := positive(z.left(z.open()))
	for i, t := range tracks {
		part := unit(free / float64(len(tracks)-i))
		t.base += part
		free -= part
	}
}

// flex gives the flexible tracks their size.
func (z *sizing) flex() {
	all, fr := z.open(), float32(0)
	if z.space == minContent || !crosses(all) {
		return
	}
	if z.space == maxContent {
		fr = z.freeFraction(all)
	} else {
		fr = fraction(all, z.space-z.gaps(all))
	}
	left := float32(0) // what rounding has cut from the tracks before
	for _, t := range all {
		if !t.flexible() {
			continue
		}
		share := float32(float32(fr*float32(t.high.Value)) + left)
		if size := math.Floor(float64(share) + tiny); size >= t.base*64 {
			t.base, left = size/64, max(0, float32(share-float32(size)))
		}
	}
}

// crosses says whether one of some tracks is flexible.
func crosses(tracks []*track) bool {
	for _, t := range tracks {
		if t.flexible() {
			return true
		}
	}
	return false
}

// freeFraction gives the size of 1fr when the content decides: the largest that a track or an item needs.
func (z *sizing) freeFraction(all []*track) (fr float32) {
	for _, t := range all {
		if t.flexible() {
			fr = max(fr, float32(float32(t.base*64)/max(1, float32(t.high.Value))))
		}
	}
	for _, c := range z.cells {
		if tracks := z.tracksOf(c); crosses(tracks) {
			fr = max(fr, fraction(tracks, z.measure(c, maxContent)-z.gaps(tracks)))
		}
	}
	return fr
}

// tiny is the step between 1 and the next number, which browsers add before they round a track down.
const tiny = 0x1p-52

// fraction gives the size of 1fr when tracks fill a room.
// Browsers do this in numbers of 32 bits and in steps of 1/64 px. Every operation here rounds as theirs does: the conversions
// keep the compiler from joining two operations into one.
func fraction(tracks []*track, room float64) float32 {
	fixed := map[*track]bool{}
	for {
		left, sum := room, float32(0)
		for _, t := range tracks {
			if t.flexible() && !fixed[t] {
				sum = float32(sum + float32(t.high.Value))
			} else {
				left -= t.base
			}
		}
		fr := float32(float32(positive(left)*64) / max(sum, 1))
		before := len(fixed)
		for _, t := range tracks {
			if t.flexible() && float64(float32(fr*float32(t.high.Value))) < t.base*64-epsilon {
				fixed[t] = true
			}
		}
		if len(fixed) == before {
			return fr
		}
	}
}

// asked is an item whose size in the other axis is known as far as it can be.
type asked struct {
	frame
	size, parent pair
	around       float64 // the margins, and how far the item goes down to its baseline
}

func (z *sizing) ask(c *cell) asked {
	q := asked{}
	a, o := z.axis, z.over
	q.parent[a], q.parent[o] = unknown, z.crossOf(c)
	q.frame = box(c.Node, q.parent, pair{maxContent, maxContent})
	q.size = c.fill(&q.frame, q.frame.size)
	if !known(q.frame.size[o]) && c.stretches(o) && known(q.parent[o]) && !(c.Style.Ratio > 0 && known(q.frame.size[a])) {
		q.size[o] = q.limit(o, q.parent[o]-q.margin.sum()[o])
		if c.Style.Ratio > 0 {
			q.size[a] = c.ratio(&q.frame, o, q.size[o])
		}
	}
	q.size[o] = clamp(q.size[o], q.min[o], q.max[o])
	if q.around = q.margin.sum()[a]; a == Y {
		q.around += c.shim
	}
	return q
}

// crossOf gives the size of the area of an item in the other axis. Before the rows are sized, those with a fixed size are known.
func (z *sizing) crossOf(c *cell) float64 {
	if z.axis == Y || z.sized {
		return z.span(c, z.over)
	}
	sum := z.gap[Y] * float64(c.span[Y]-1)
	for _, t := range z.tracks[Y][c.from[Y] : c.from[Y]+c.span[Y]] {
		if t.empty {
			return unknown
		}
		sum += atLeast(t.high.of(z.percent[Y]), t.low.of(z.percent[Y]))
	}
	return sum
}

// measure gives the outer size of an item in a room.
func (z *sizing) measure(c *cell, room float64) float64 {
	q := z.ask(c)
	size := q.size[z.axis]
	if !known(size) {
		size = z.inside(c, &q, room)
	}
	return q.limit(z.axis, size) + q.around
}

// inside gives the size that the content of an item wants.
func (z *sizing) inside(c *cell, q *asked, room float64) float64 {
	in := input{known: q.size, parent: q.parent, room: pair{maxContent, maxContent}}
	in.known[z.axis], in.room[z.axis] = unknown, room
	if o := z.over; !known(in.known[o]) && known(q.parent[o]) {
		in.room[o] = positive(q.parent[o] - q.margin.sum()[o])
	}
	return c.Node.compute(in).size[z.axis]
}

// least gives the smallest outer size of an item: its size or its least size, else the one of its content where an automatic
// track holds it.
func (z *sizing) least(c *cell) float64 {
	q, a := z.ask(c), z.axis
	if known(q.frame.size[a]) {
		return q.limit(a, q.frame.size[a]) + q.around
	}
	if known(q.min[a]) || c.hides() || !z.automatic(c) {
		return math.Max(orZero(q.min[a]), q.edge[a]) + q.around
	}
	size := atMost(z.inside(c, &q, minContent), q.max[a]) + q.around
	if word := c.Style.Size[a].Unit; word <= Auto || word == Percent {
		fixed := z.between * float64(c.span[a]-1)
		for i := range c.span[a] {
			fixed += z.list[c.from[a]+i].high.of(z.base) // not known as soon as one is not fixed
		}
		size = atMost(size, fixed)
	}
	return math.Max(size, q.edge[a]+q.around)
}

// automatic says whether the tracks of an item give it an automatic least size.
func (z *sizing) automatic(c *cell) bool {
	some, flexible := false, false
	for i := range c.span[z.axis] {
		t := &z.list[c.from[z.axis]+i]
		some, flexible = some || t.lowAuto(), flexible || t.flexible()
	}
	return some && !(flexible && c.span[z.axis] > 1)
}
