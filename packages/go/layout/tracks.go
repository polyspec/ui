package layout

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
)

// track is one column or row. Its size runs from base to limit.
type track struct {
	low, high   Length
	fit         Length // the argument of fit-content()
	base, limit float64
	planned     float64
	unbounded   bool // its limit may grow with the next items although it is known now
	at          float64
	empty       bool // an auto-fit track without items: it and its gap take no room
}

type trackList struct {
	before, repeat, after []track
	fit                   bool // auto-fit and not auto-fill
}

const maxTracks = 1000

// parseTracks reads the value of grid-template-columns or of grid-auto-columns. Lines have numbers, no names.
func parseTracks(s string) (l trackList, err error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return l, nil
	}
	into := &l.before
	for _, word := range split(s, ' ') {
		if inner, ok := call(word, "repeat"); ok {
			count, list, ok := strings.Cut(inner, ",")
			if !ok {
				return l, fmt.Errorf("layout: '%s' repeats nothing", word)
			}
			part, err := parseTracks(list)
			if err != nil {
				return l, err
			}
			count = strings.TrimSpace(count)
			if count == "auto-fill" || count == "auto-fit" {
				if l.repeat != nil {
					return l, fmt.Errorf("layout: '%s' repeats twice by the room", s)
				}
				l.repeat, l.fit, into = part.before, count == "auto-fit", &l.after
				continue
			}
			n, err := strconv.Atoi(count)
			if err != nil || n < 1 || n*len(part.before) > maxTracks {
				return l, fmt.Errorf("layout: '%s' is no number of tracks", count)
			}
			for range n {
				*into = append(*into, part.before...)
			}
			continue
		}
		t, err := parseTrack(word)
		if err != nil {
			return l, err
		}
		*into = append(*into, t)
	}
	if len(l.before)+len(l.after) > maxTracks {
		return l, fmt.Errorf("layout: more than %d tracks", maxTracks)
	}
	return l, nil
}

func parseTrack(word string) (t track, err error) {
	if inner, ok := call(word, "minmax"); ok {
		parts := split(inner, ',')
		if len(parts) != 2 {
			return t, fmt.Errorf("layout: '%s' is no track", word)
		}
		if t.low, err = ParseLength(parts[0]); err == nil {
			t.high, err = ParseLength(parts[1])
		}
		if t.low.Unit == Fraction {
			return t, fmt.Errorf("layout: '%s' has a flexible least size", word)
		}
		return t, err
	}
	if inner, ok := call(word, "fit-content"); ok {
		t.low, t.high = Length{Unit: Auto}, Length{Unit: MaxContent}
		t.fit, err = ParseLength(inner)
		return t, err
	}
	l, err := ParseLength(word)
	t.low, t.high = l, l
	if l.Unit == Fraction {
		t.low = Length{Unit: Auto}
	}
	return t, err
}

// call gives what stands in the brackets of name(...).
func call(s, name string) (string, bool) {
	inner, ok := strings.CutPrefix(s, name+"(")
	if !ok {
		return "", false
	}
	return strings.CutSuffix(inner, ")")
}

// split cuts at a letter that stands outside of brackets.
func split(s string, at byte) (out []string) {
	depth, from := 0, 0
	for i := 0; i <= len(s); i++ {
		if i == len(s) || depth == 0 && s[i] == at {
			if word := strings.TrimSpace(s[from:i]); word != "" {
				out = append(out, word)
			}
			from = i + 1
			continue
		}
		switch s[i] {
		case '(':
			depth++
		case ')':
			depth--
		}
	}
	return out
}

// sizing finds the sizes of the tracks of one axis.
type sizing struct {
	tracks  []track
	items   []*cell
	axis    int
	gap     float64
	room    float64 // the size of the content box, or what it is sized under: maxContent or minContent
	percent float64 // the base of percentages
	stretch bool
	// The container asks how wide its content is. A row that may be as high as it wants is none of this.
	constrained bool
	// size gives the outer size of an item in this axis for a room.
	size func(c *cell, room float64) float64
	// least gives the smallest outer size of an item.
	least func(c *cell) float64
}

func (t *track) lowAuto() bool { return t.low.Unit == Auto || t.low.Unit == Unset }

// stretches says whether the track takes a part of the room that is left.
func (t *track) stretches() bool { return !t.empty && t.high.Unit <= Auto && t.fit.Unit == Unset }
func (t *track) flexible() bool  { return t.high.Unit == Fraction }

func intrinsic(l Length) bool { return l.Unit <= Auto || l.Unit == MinContent || l.Unit == MaxContent }

func (z *sizing) resolve(l Length) Length {
	if l.Unit == Percent && !known(z.percent) {
		return Length{Unit: Auto}
	}
	return l
}

func (z *sizing) run() {
	for i := range z.tracks {
		t := &z.tracks[i]
		t.low, t.high = z.resolve(t.low), z.resolve(t.high)
		t.base, t.limit, t.unbounded = 0, maxContent, false
		if t.empty {
			t.limit = 0
			continue
		}
		if v := t.low.of(z.percent); known(v) {
			t.base = v
		}
		if v := t.high.of(z.percent); known(v) {
			t.limit = math.Max(v, t.base)
		}
	}
	z.content()
	z.maximize()
	z.flex()
	if free := z.room - z.total(); z.stretch && definite(z.room) && free > 0 {
		n := 0.0
		for i := range z.tracks {
			if t := &z.tracks[i]; t.stretches() {
				n++
			}
		}
		for i := range z.tracks {
			if t := &z.tracks[i]; t.stretches() {
				part := unit(free / n)
				t.base += part
				free -= part
				n--
			}
		}
	}
}

func (z *sizing) gaps(from, to int) (sum float64) {
	seen := false
	for i := from; i < to; i++ {
		if z.tracks[i].empty {
			continue
		}
		if seen {
			sum += z.gap
		}
		seen = true
	}
	return sum
}

func (z *sizing) total() float64 {
	sum := z.gaps(0, len(z.tracks))
	for i := range z.tracks {
		sum += z.tracks[i].base
	}
	return sum
}

func (z *sizing) spanned(c *cell) []*track {
	out := make([]*track, 0, c.span[z.axis])
	for i := c.from[z.axis]; i < c.from[z.axis]+c.span[z.axis]; i++ {
		if !z.tracks[i].empty {
			out = append(out, &z.tracks[i])
		}
	}
	return out
}

// content grows the tracks that their items decide, first by the items of one track, then by those of two, and so on. The items
// that cross a flexible track come last and together.
func (z *sizing) content() {
	groups := map[int][]*cell{}
	var flexible []*cell
	most := 0
	for _, c := range z.items {
		spans, flex := false, false
		for _, t := range z.spanned(c) {
			spans = spans || intrinsic(t.low) || intrinsic(t.high)
			flex = flex || t.flexible()
		}
		n := c.span[z.axis]
		switch {
		case flex:
			flexible = append(flexible, c)
		case spans:
			groups[n] = append(groups[n], c)
			most = max(most, n)
		}
	}
	for n := 1; n <= most; n++ {
		z.group(groups[n], false)
	}
	z.group(flexible, true)
	for i := range z.tracks {
		if t := &z.tracks[i]; t.limit == maxContent && !t.flexible() && intrinsic(t.high) {
			t.limit = t.base
		}
	}
}

func (z *sizing) group(items []*cell, flex bool) {
	if len(items) == 0 {
		return
	}
	type want struct{ least, low, high float64 }
	wants := make([]want, len(items))
	for i, c := range items {
		w := want{z.least(c), z.size(c, minContent), z.size(c, maxContent)}
		// Under a content constraint, an item counts with no more than its tracks can hold.
		wants[i] = w
	}
	limited := func(c *cell, size float64) float64 {
		room := z.gaps(c.from[z.axis], c.from[z.axis]+c.span[z.axis])
		for _, t := range z.spanned(c) {
			most := t.high.of(z.percent)
			if v := t.fit.of(z.percent); known(v) {
				most = v
			}
			if !known(most) {
				return size
			}
			room += most
		}
		return math.Max(math.Min(size, room), z.least(c))
	}
	step := func(size func(i int) float64, affected, beyond func(t *track) bool, limits bool) {
		for i := range z.tracks {
			z.tracks[i].planned = 0
		}
		touched := map[*track]bool{}
		for i, c := range items {
			var grow []*track
			space := size(i) - z.gaps(c.from[z.axis], c.from[z.axis]+c.span[z.axis])
			for _, t := range z.spanned(c) {
				if limits && t.limit != maxContent {
					space -= t.limit
				} else {
					space -= t.base
				}
				if affected(t) && (!flex || t.flexible()) {
					grow = append(grow, t)
				}
			}
			if len(grow) == 0 {
				continue
			}
			z.distribute(math.Max(0, space), grow, beyond, limits, flex)
			for _, t := range grow {
				touched[t] = true
			}
		}
		for i := range z.tracks {
			t := &z.tracks[i]
			if !touched[t] {
				continue
			}
			if !limits {
				t.base += t.planned
			} else if t.limit == maxContent {
				t.limit = t.base + t.planned
			} else {
				t.limit += t.planned
			}
		}
	}
	step(func(i int) float64 {
		return wants[i].least
	}, func(t *track) bool { return intrinsic(t.low) }, func(t *track) bool { return intrinsic(t.high) || t.fit.Unit != Unset }, false)
	step(func(i int) float64 { return wants[i].low }, func(t *track) bool { return t.low.Unit == MinContent || t.low.Unit == MaxContent },
		func(t *track) bool { return intrinsic(t.high) || t.fit.Unit != Unset }, false)
	if z.constrained && z.room == maxContent {
		step(func(i int) float64 { return limited(items[i], wants[i].high) }, func(t *track) bool { return t.lowAuto() && t.high.Unit != MinContent || t.low.Unit == MaxContent },
			func(t *track) bool { return t.high.Unit <= Auto || t.high.Unit == MaxContent }, false)
	}
	step(func(i int) float64 { return wants[i].high }, func(t *track) bool { return t.low.Unit == MaxContent },
		func(t *track) bool { return t.high.Unit <= Auto || t.high.Unit == MaxContent }, false)
	for i := range z.tracks {
		z.tracks[i].limit = math.Max(z.tracks[i].limit, z.tracks[i].base)
	}
	if flex {
		return
	}
	for i := range z.tracks {
		z.tracks[i].unbounded = false
	}
	endless := map[*track]bool{}
	for i := range z.tracks {
		if t := &z.tracks[i]; t.limit == maxContent && intrinsic(t.high) {
			endless[t] = true
		}
	}
	step(func(i int) float64 { return wants[i].low }, func(t *track) bool { return intrinsic(t.high) }, nil, true)
	for t := range endless {
		t.unbounded = t.limit != maxContent
	}
	step(func(i int) float64 { return wants[i].high }, func(t *track) bool { return t.high.Unit <= Auto || t.high.Unit == MaxContent }, nil, true)
	for i := range z.tracks {
		z.tracks[i].unbounded = false
	}
}

// distribute shares the room that an item lacks among tracks, equally up to their limits, or by their factors when they are flexible.
func (z *sizing) distribute(space float64, grow []*track, beyond func(*track) bool, limits, flex bool) {
	extra := make([]float64, len(grow))
	if flex {
		sum := 0.0
		for _, t := range grow {
			sum += t.high.Value
		}
		for i, t := range grow {
			if sum > 0 {
				extra[i] = unit(space * t.high.Value / sum)
				sum -= t.high.Value
			} else {
				extra[i] = unit(space / float64(len(grow)-i))
			}
			space -= extra[i]
		}
		space = 0
	}
	room := func(i int) float64 {
		t := grow[i]
		if limits {
			if t.limit == maxContent || t.unbounded {
				if v := t.fit.of(z.percent); known(v) {
					from := t.limit
					if from == maxContent {
						from = t.base
					}
					return math.Max(0, math.Max(v, t.base)-from-extra[i])
				}
				return maxContent
			}
			return 0
		}
		limit := t.limit
		if v := t.fit.of(z.percent); known(v) {
			limit = math.Min(limit, v)
		}
		return math.Max(0, limit-t.base-extra[i])
	}
	// The tracks with the least room come first, and each takes its part of what the ones before it have left.
	share := func(open []int, capped bool) {
		if capped {
			sort.SliceStable(open, func(a, b int) bool { return room(open[a]) < room(open[b]) })
		}
		for k, i := range open {
			give := unit(space / float64(len(open)-k))
			if capped {
				give = math.Min(give, room(i))
			}
			extra[i] += give
			space -= give
		}
	}
	all := make([]int, len(grow))
	for i := range grow {
		all[i] = i
	}
	share(all, true)
	if space > epsilon && !limits {
		var open []int
		for i, t := range grow {
			if beyond(t) {
				open = append(open, i)
			}
		}
		if len(open) == 0 {
			open = all
		}
		share(open, false)
	}
	for i, t := range grow {
		t.planned = math.Max(t.planned, extra[i])
	}
}

func (z *sizing) maximize() {
	if z.room == minContent {
		return
	}
	if z.room == maxContent {
		for i := range z.tracks {
			if t := &z.tracks[i]; t.limit != maxContent {
				t.base = math.Max(t.base, t.limit)
			}
		}
		return
	}
	free := z.room - z.total()
	if free > epsilon {
		var open []*track
		for i := range z.tracks {
			if t := &z.tracks[i]; t.limit > t.base+epsilon && !t.flexible() {
				open = append(open, t)
			}
		}
		if len(open) == 0 {
			return
		}
		sort.SliceStable(open, func(a, b int) bool { return open[a].limit-open[a].base < open[b].limit-open[b].base })
		for k, t := range open {
			give := math.Min(unit(free/float64(len(open)-k)), t.limit-t.base)
			t.base += give
			free -= give
		}
		return
	}
}

// fraction gives the size of 1fr when tracks fill a room.
// Browsers do this in numbers of 32 bits and in steps of 1/64 px. Every operation here rounds as theirs does: the conversions
// keep the compiler from joining two operations into one.
func (z *sizing) fraction(tracks []*track, room float64) float32 {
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
		fr := float32(float32(math.Max(0, left)*64) / max(sum, 1))
		again := false
		for _, t := range tracks {
			if t.flexible() && !fixed[t] && float64(float32(fr*float32(t.high.Value))) < t.base*64-epsilon {
				fixed[t], again = true, true
			}
		}
		if !again {
			return fr
		}
	}
}

// tiny is the step between 1 and the next number, which browsers add before they round a track down.
const tiny = 0x1p-52

func (z *sizing) flex() {
	var all []*track
	some := false
	for i := range z.tracks {
		if t := &z.tracks[i]; !t.empty {
			all = append(all, t)
			some = some || t.flexible()
		}
	}
	if !some || z.room == minContent {
		return
	}
	fr := float32(0)
	if z.room == maxContent {
		for _, t := range all {
			if t.flexible() {
				fr = max(fr, float32(float32(t.base*64)/max(1, float32(t.high.Value))))
			}
		}
		for _, c := range z.items {
			tracks, flexible := z.spanned(c), false
			for _, t := range tracks {
				flexible = flexible || t.flexible()
			}
			if flexible {
				fr = max(fr, z.fraction(tracks, z.size(c, maxContent)-z.gaps(c.from[z.axis], c.from[z.axis]+c.span[z.axis])))
			}
		}
	} else {
		fr = z.fraction(all, z.room-z.gaps(0, len(z.tracks)))
	}
	left := float32(0) // what rounding has cut from the tracks before
	for _, t := range all {
		if t.flexible() {
			share := float32(float32(fr*float32(t.high.Value)) + left)
			if size := math.Floor(float64(share) + tiny); size >= t.base*64 {
				t.base, left = size/64, max(0, float32(share-float32(size)))
			}
		}
	}
}
