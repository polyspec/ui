package layout

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// track stands for all columns or rows of one kind between two edges of items, as browsers size them. Its size runs from base to
// limit. None of them is ever stored on its own, so a grid may have as many as browsers allow.
type track struct {
	low, high   Length
	fit         Length // the argument of fit-content()
	count       int
	base, limit float64
	unbounded   bool // its limit may grow with the next items although it is known now
	at          float64
	empty       bool    // an auto-fit track without items: it and its gap take no room
	most        float64 // the argument of fit-content() in px
}

// run is a list of tracks that repeats itself.
type run struct {
	tracks []track
	count  int  // of the tracks, with the repeated ones
	phase  int  // the place in the list where the run begins
	fit    bool // its tracks are empty until an item stands in them
}

type trackList struct {
	before, after []run
	repeat        []track // by the room
	fit           bool    // auto-fit and not auto-fill
}

// maxTracks is kGridMaxTracks of browsers. What goes beyond is cut to it, and is no error.
const maxTracks = 10_000_000

// count reads a whole number, and cuts one that is too large.
func count(s string) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(s))
	if errors.Is(err, strconv.ErrRange) {
		err = nil
	}
	return max(-maxTracks, min(n, maxTracks)), err
}

// parseTracks reads the value of grid-template-columns or of grid-auto-columns. Lines have numbers, no names.
func parseTracks(s string) (l trackList, err error) {
	s = strings.TrimSpace(s)
	if s == "" || s == "none" {
		return l, nil
	}
	into := &l.before
	for _, word := range split(s, ' ') {
		if inner, ok := call(word, "repeat"); ok {
			times, list, ok := strings.Cut(inner, ",")
			if !ok {
				return l, fmt.Errorf("layout: '%s' repeats nothing", word)
			}
			if strings.Contains(list, "repeat(") {
				return l, fmt.Errorf("layout: '%s' has a repeat in a repeat", word)
			}
			inside, err := parseTracks(list)
			if err != nil {
				return l, err
			}
			var part []track
			for _, r := range inside.before {
				part = append(part, r.tracks...)
			}
			if len(part) == 0 {
				return l, fmt.Errorf("layout: '%s' repeats nothing", word)
			}
			times = strings.TrimSpace(times)
			if times == "auto-fill" || times == "auto-fit" {
				if l.repeat != nil {
					return l, fmt.Errorf("layout: '%s' repeats twice by the room", s)
				}
				l.repeat, l.fit, into = part, times == "auto-fit", &l.after
				continue
			}
			n, err := count(times)
			if err != nil || n < 1 {
				return l, fmt.Errorf("layout: '%s' is no number of tracks", times)
			}
			*into = append(*into, run{tracks: part, count: min(n, maxTracks/len(part)) * len(part)})
			continue
		}
		t, err := parseTrack(word)
		if err != nil {
			return l, err
		}
		*into = append(*into, run{tracks: []track{t}, count: 1})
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

func (t *track) lowAuto() bool { return t.low.Unit == Auto || t.low.Unit == Unset }

// stretches says whether the track takes a part of the room that is left.
func (t *track) stretches() bool { return !t.empty && t.high.Unit <= Auto && t.fit.Unit == Unset }
func (t *track) flexible() bool  { return t.high.Unit == Fraction }

// factor gives the flex factor of all tracks that this one stands for.
func (t *track) factor() float32 { return float32(float32(t.high.Value) * float32(t.count)) }

// intrinsic says whether the content decides the length, and for a track one of its two.
func intrinsic(l Length) bool { return l.Unit <= Auto || l.Unit == MinContent || l.Unit == MaxContent }

func (t *track) intrinsic() bool { return intrinsic(t.low) || intrinsic(t.high) }
