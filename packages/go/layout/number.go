package layout

import "math"

// Every length is a step of 1/64 px, as in browsers. What adds, subtracts or compares lengths stays on these steps by itself; what
// divides or multiplies goes through one of the three functions here.

// unit cuts a length to a step, towards zero.
func unit(v float64) float64 { return math.Trunc(v*64) / 64 }

// down cuts towards the start, also before it.
func down(v float64) float64 { return math.Floor(v*64) / 64 }

// nearest rounds to a step.
func nearest(v float64) float64 { return math.Round(v*64) / 64 }

const epsilon = 1e-6

// pair holds a value for each axis. One that is not known is NaN.
type pair [2]float64

var unknown = math.NaN()

func known(v float64) bool { return v == v }

// The room of an axis is a number, or one of these.
var (
	maxContent = math.Inf(1)
	minContent = math.Inf(-1)
)

func definite(room float64) bool { return !math.IsInf(room, 0) }

func or(a, b float64) float64 {
	if known(a) {
		return a
	}
	return b
}

func orZero(v float64) float64 { return or(v, 0) }

// atMost and atLeast leave a value alone when the limit is not known.
func atMost(v, limit float64) float64 {
	if limit < v {
		return limit
	}
	return v
}

func atLeast(v, limit float64) float64 {
	if limit > v {
		return limit
	}
	return v
}

func clamp(v, low, high float64) float64 { return atLeast(atMost(v, high), low) }

// positive is the larger of a length and 0; one that is not known stays so.
func positive(v float64) float64 { return math.Max(0, v) }

// edges holds a length for both sides of each axis.
type edges [2][2]float64

func (e edges) sum() pair { return pair{e[X][0] + e[X][1], e[Y][0] + e[Y][1]} }

// mirror swaps the sides of the axes that run backwards.
func mirror[E ~[2][2]T, T any](e E, backwards [2]bool) E {
	for a := range e {
		if backwards[a] {
			e[a][0], e[a][1] = e[a][1], e[a][0]
		}
	}
	return e
}
