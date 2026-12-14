// Package layout gives the boxes of a tree of CSS styles: flex, block and grid, as a browser lays them out. It draws nothing.
package layout

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Unit is the kind of a Length.
type Unit uint8

const (
	Unset Unit = iota
	Auto
	Px
	Percent
	MinContent
	MaxContent
	FitContent
	Stretch
	Content
	Fraction
)

// Length is a CSS size. Percent holds 0.5 for 50%.
type Length struct {
	Unit  Unit
	Value float64
}

// The axes. Every pair of sizes or edges is indexed by them.
const (
	X = 0
	Y = 1
)

// Edges holds lengths by axis, and for each axis the left or top one first.
type Edges [2][2]Length

// Display, Overflow and the alignments hold the CSS words.
type Style struct {
	Display, Position                         string
	ContentBox, RTL                           bool
	Overflow                                  [2]string
	Size, Min, Max                            [2]Length
	Inset, Margin, Padding, Border            Edges
	Direction, Wrap                           string
	Grow, Shrink                              float64
	Basis                                     Length
	AlignItems, AlignSelf, AlignContent       string
	JustifyItems, JustifySelf, JustifyContent string
	Gap                                       [2]Length // column-gap, then row-gap
	Ratio                                     float64
	Order                                     int
	TextAlign                                 string
	grid                                      *gridStyle
}

// Initial is the style of an element that says nothing.
func Initial() Style { return Style{Display: "block", Position: "static", Shrink: 1} }

func number(s string) (float64, error) {
	v, err := strconv.ParseFloat(strings.TrimSpace(s), 64)
	if err == nil && (math.IsNaN(v) || math.IsInf(v, 0)) {
		err = fmt.Errorf("no finite number")
	}
	return v, err
}

var words = map[string]Unit{"auto": Auto, "none": Auto, "normal": Auto, "min-content": MinContent, "max-content": MaxContent, "fit-content": FitContent, "stretch": Stretch, "content": Content}

// ParseLength reads one CSS length in px, per cent or a word.
func ParseLength(s string) (Length, error) {
	s = strings.TrimSpace(s)
	if u, ok := words[s]; ok {
		return Length{Unit: u}, nil
	}
	unit, scale := Px, 1.0
	digits, ok := strings.CutSuffix(s, "px")
	if !ok {
		if digits, ok = strings.CutSuffix(s, "%"); ok {
			unit, scale = Percent, 0.01
		} else if digits, ok = strings.CutSuffix(s, "fr"); ok {
			unit = Fraction
		} else if s != "0" {
			return Length{}, fmt.Errorf("layout: '%s' is no length", s)
		} else {
			digits = s
		}
	}
	v, err := number(digits)
	if err != nil {
		return Length{}, fmt.Errorf("layout: '%s' is no length", s)
	}
	if unit == Percent {
		return Length{unit, v / 100}, nil
	}
	return Length{unit, v * scale}, nil
}

// setter puts the value of one property into a style.
type setter func(s *Style, value string) error

func lengthOf(field func(*Style) *Length) setter {
	return func(s *Style, value string) (err error) { *field(s), err = ParseLength(value); return }
}

func numberOf(field func(*Style) *float64) setter {
	return func(s *Style, value string) (err error) { *field(s), err = number(value); return }
}

// factorOf is for the factors of flex, which browsers keep in 32 bits: the sum of two shares of one is one only then.
func factorOf(field func(*Style) *float64) setter {
	return func(s *Style, value string) error {
		v, err := number(value)
		*field(s) = float64(float32(v))
		return err
	}
}

func wordOf(field func(*Style) *string) setter {
	return func(s *Style, value string) error { *field(s) = value; return nil }
}

func tracksOf(field func(*gridStyle) *trackList) setter {
	return func(s *Style, value string) (err error) { *field(s.ownGrid()), err = parseTracks(value); return }
}

// autoTracksOf is for the tracks that a grid adds by itself: these have no repeat().
func autoTracksOf(field func(*gridStyle) *trackList) setter {
	set := tracksOf(field)
	return func(s *Style, value string) error {
		if strings.Contains(value, "repeat(") {
			return fmt.Errorf("layout: '%s' repeats tracks that repeat by themselves", value)
		}
		return set(s, value)
	}
}

func spotOf(field func(*gridStyle) *spot) setter {
	return func(s *Style, value string) (err error) { *field(s.ownGrid()), err = parseSpot(value); return }
}

// ownGrid gives the grid properties of the style to change them, and gridded to read them.
func (s *Style) ownGrid() *gridStyle {
	if s.grid == nil {
		s.grid = &gridStyle{}
	}
	return s.grid
}

func (s *Style) gridded() gridStyle {
	if s.grid == nil {
		return gridStyle{}
	}
	return *s.grid
}

// properties is all of CSS that the layout knows.
var properties = map[string]setter{
	"display":               wordOf(func(s *Style) *string { return &s.Display }),
	"position":              wordOf(func(s *Style) *string { return &s.Position }),
	"overflow-x":            wordOf(func(s *Style) *string { return &s.Overflow[X] }),
	"overflow-y":            wordOf(func(s *Style) *string { return &s.Overflow[Y] }),
	"flex-direction":        wordOf(func(s *Style) *string { return &s.Direction }),
	"align-items":           wordOf(func(s *Style) *string { return &s.AlignItems }),
	"align-self":            wordOf(func(s *Style) *string { return &s.AlignSelf }),
	"align-content":         wordOf(func(s *Style) *string { return &s.AlignContent }),
	"justify-items":         wordOf(func(s *Style) *string { return &s.JustifyItems }),
	"justify-self":          wordOf(func(s *Style) *string { return &s.JustifySelf }),
	"justify-content":       wordOf(func(s *Style) *string { return &s.JustifyContent }),
	"text-align":            wordOf(func(s *Style) *string { return &s.TextAlign }),
	"width":                 lengthOf(func(s *Style) *Length { return &s.Size[X] }),
	"height":                lengthOf(func(s *Style) *Length { return &s.Size[Y] }),
	"min-width":             lengthOf(func(s *Style) *Length { return &s.Min[X] }),
	"min-height":            lengthOf(func(s *Style) *Length { return &s.Min[Y] }),
	"max-width":             lengthOf(func(s *Style) *Length { return &s.Max[X] }),
	"max-height":            lengthOf(func(s *Style) *Length { return &s.Max[Y] }),
	"flex-basis":            lengthOf(func(s *Style) *Length { return &s.Basis }),
	"column-gap":            lengthOf(func(s *Style) *Length { return &s.Gap[X] }),
	"row-gap":               lengthOf(func(s *Style) *Length { return &s.Gap[Y] }),
	"flex-grow":             factorOf(func(s *Style) *float64 { return &s.Grow }),
	"flex-shrink":           factorOf(func(s *Style) *float64 { return &s.Shrink }),
	"grid-template-columns": tracksOf(func(g *gridStyle) *trackList { return &g.template[X] }),
	"grid-template-rows":    tracksOf(func(g *gridStyle) *trackList { return &g.template[Y] }),
	"grid-auto-columns":     autoTracksOf(func(g *gridStyle) *trackList { return &g.auto[X] }),
	"grid-auto-rows":        autoTracksOf(func(g *gridStyle) *trackList { return &g.auto[Y] }),
	"grid-column-start":     spotOf(func(g *gridStyle) *spot { return &g.start[X] }),
	"grid-column-end":       spotOf(func(g *gridStyle) *spot { return &g.end[X] }),
	"grid-row-start":        spotOf(func(g *gridStyle) *spot { return &g.start[Y] }),
	"grid-row-end":          spotOf(func(g *gridStyle) *spot { return &g.end[Y] }),
	"aspect-ratio":          setRatio,
	"flex-wrap":             setWrap,
	"box-sizing":            func(s *Style, value string) error { s.ContentBox = value == "content-box"; return nil },
	"direction":             func(s *Style, value string) error { s.RTL = value == "rtl"; return nil },
	"order":                 func(s *Style, value string) (err error) { s.Order, err = strconv.Atoi(value); return },
	"grid-auto-flow": func(s *Style, value string) error {
		g := s.ownGrid()
		g.column, g.dense = strings.Contains(value, "column"), strings.Contains(value, "dense")
		return nil
	},
}

func init() {
	for i, side := range []string{"left", "right", "top", "bottom"} {
		axis, end := i/2, i%2
		properties[side] = lengthOf(func(s *Style) *Length { return &s.Inset[axis][end] })
		properties["margin-"+side] = lengthOf(func(s *Style) *Length { return &s.Margin[axis][end] })
		properties["padding-"+side] = lengthOf(func(s *Style) *Length { return &s.Padding[axis][end] })
		properties["border-"+side+"-width"] = lengthOf(func(s *Style) *Length { return &s.Border[axis][end] })
	}
}

// Set takes one CSS property. A property that the layout does not know is an error, never ignored.
func (s *Style) Set(name, value string) error {
	set, ok := properties[name]
	if !ok {
		return fmt.Errorf("layout: the property '%s' is not known", name)
	}
	return set(s, strings.TrimSpace(value))
}

func setWrap(s *Style, value string) error {
	if value != "nowrap" && value != "wrap" && value != "wrap-reverse" {
		return fmt.Errorf("layout: flex-wrap does not know '%s'", value)
	}
	s.Wrap = value
	return nil
}

func setRatio(s *Style, value string) error {
	s.Ratio = 0
	if value == "auto" {
		return nil
	}
	w, h, two := strings.Cut(strings.TrimPrefix(value, "auto "), "/")
	if !two {
		h = "1"
	}
	a, wrong := number(w)
	b, bad := number(h)
	if wrong != nil || bad != nil {
		return fmt.Errorf("layout: '%s' is no aspect ratio", value)
	}
	if a > 0 && b > 0 {
		s.Ratio = a / b
	}
	return nil
}
