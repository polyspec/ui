package layout

import (
	"fmt"
	"strconv"
	"strings"
)

// track is one column or row. Its size runs from base to limit.
type track struct {
	low, high   Length
	fit         Length // the argument of fit-content()
	base, limit float64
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

func (t *track) lowAuto() bool { return t.low.Unit == Auto || t.low.Unit == Unset }

// stretches says whether the track takes a part of the room that is left.
func (t *track) stretches() bool { return !t.empty && t.high.Unit <= Auto && t.fit.Unit == Unset }
func (t *track) flexible() bool  { return t.high.Unit == Fraction }

// intrinsic says whether the content decides the length, and for a track one of its two.
func intrinsic(l Length) bool { return l.Unit <= Auto || l.Unit == MinContent || l.Unit == MaxContent }

func (t *track) intrinsic() bool { return intrinsic(t.low) || intrinsic(t.high) }
