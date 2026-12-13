package layout

import "strings"

// All alignments follow one rule: a word of CSS is first resolved along an axis to a place, seen from the start of that axis, and
// then the free room gives the offset. Nothing else in this package reads the words.

type place uint8

const (
	normal place = iota
	start
	center
	end
	stretch
	baseline
	between
	around
	evenly
)

// mirrored gives the place as seen from the other end of the axis.
func (p place) mirrored() place {
	switch p {
	case start:
		return end
	case end:
		return start
	}
	return p
}

// overflow says what happens when the box is larger than its room.
type overflow uint8

const (
	anyhow overflow = iota
	safe
	unsafe
)

type alignment struct {
	place
	overflow
}

// direction is the way that an axis runs.
type direction struct {
	vertical bool
	rtl      bool // the writing of the container
	own      bool // the writing of the box that is aligned is from right to left
	reversed bool // the axis of a flex box runs against the writing
}

// plainWords are the same along every axis. flex-start follows the axis itself, the others in resolve follow the writing.
var plainWords = map[string]place{
	"": normal, "auto": normal, "normal": normal, "stretch": stretch, "baseline": baseline, "center": center,
	"space-between": between, "space-around": around, "space-evenly": evenly, "flex-start": start, "flex-end": end,
}

func (d direction) resolve(word string) alignment {
	out := alignment{}
	if rest, ok := strings.CutPrefix(word, "safe "); ok {
		word, out.overflow = rest, safe
	} else if rest, ok := strings.CutPrefix(word, "unsafe "); ok {
		word, out.overflow = rest, unsafe
	}
	if p, ok := plainWords[word]; ok {
		out.place = p
		return out
	}
	out.place = start
	if d.atEnd(word) != d.reversed {
		out.place = end
	}
	return out
}

// atEnd says whether a word names the end of the writing.
func (d direction) atEnd(word string) bool {
	turned := !d.vertical && d.rtl != d.own
	switch word {
	case "end":
		return true
	case "self-start":
		return turned
	case "self-end":
		return !turned
	case "left":
		return !d.vertical && d.rtl
	case "right":
		return !d.vertical && !d.rtl
	}
	return false
}

// or gives another place to what has none of its own.
func (a alignment) or(p place) alignment {
	if a.place == normal {
		a.place = p
	}
	return a
}

// fills says whether a box without a size takes the whole room.
func (a alignment) fills() bool { return a.place == normal || a.place == stretch }

// fitting gives the alignment for the room that is there: what may not leave the box goes to the start of the writing.
func (a alignment) fitting(free float64, reversed bool) alignment {
	if free >= 0 {
		return alignment{place: a.place}
	}
	switch {
	case a.overflow == safe || a.place == around || a.place == evenly:
		if reversed {
			return alignment{place: end}
		}
		return alignment{place: start}
	case a.place == between:
		return alignment{place: start}
	}
	return alignment{place: a.place}
}

// spread gives the place of the first of n parts, and the room between two of them, which is exact.
func (a alignment) spread(free float64, n int) (first, gap float64) {
	count := float64(n)
	switch a.place {
	case end:
		return free, 0
	case center:
		return unit(free / 2), 0
	case between:
		if n > 1 {
			return 0, free / (count - 1)
		}
	case around:
		if n == 0 {
			return unit(free / 2), 0
		}
		return unit(free / count / 2), free / count
	case evenly:
		return unit(free / (count + 1)), free / (count + 1)
	}
	return 0, 0
}

// shares gives what the alignment adds to the place of each of n parts. Rounding begins at the start of the writing, also when
// the axis runs the other way.
func (a alignment) shares(free float64, n int, reversed bool) func(k int) float64 {
	a = a.fitting(free, reversed)
	if a.fills() || a.place == baseline || a.place == between && n < 2 {
		a.place = start // of the axis, which the other end must not take for its own
	}
	if reversed {
		a.place = a.mirrored()
	}
	first, gap := a.spread(free, n)
	if reversed {
		return func(k int) float64 { return free - first - nearest(gap*float64(n-1-k)) }
	}
	return func(k int) float64 { return first + nearest(gap*float64(k)) }
}

// offset gives the place of one box.
func (a alignment) offset(free float64, reversed bool) float64 { return a.shares(free, 1, reversed)(0) }

// within does so for a box whose automatic margins take the free room first.
func (a alignment) within(free float64, auto [2]bool, reversed bool) float64 {
	switch {
	case auto[0] && auto[1]:
		return unit(positive(free) / 2)
	case auto[0]:
		return positive(free)
	case auto[1]:
		return 0
	}
	return a.offset(free, reversed)
}

// point gives the point of a range that the alignment names. The middle is cut to a step, before the size of the box counts.
func (a alignment) point(from, to float64) float64 {
	switch a.place {
	case end:
		return to
	case center:
		return down((from + to) / 2)
	}
	return from
}
