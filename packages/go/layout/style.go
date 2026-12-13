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
	Grid                                      *GridStyle
}

// GridStyle holds the CSS text of the grid properties.
type GridStyle struct {
	Columns, Rows, Areas, AutoColumns, AutoRows, Flow string
	ColumnStart, ColumnEnd, RowStart, RowEnd          string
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

var sides = []struct {
	name       string
	axis, side int
}{{"left", X, 0}, {"right", X, 1}, {"top", Y, 0}, {"bottom", Y, 1}}

// Set takes one CSS property. A property that the layout does not know is an error, never ignored.
func (s *Style) Set(name, value string) error {
	value = strings.TrimSpace(value)
	length := func(to *Length) (err error) { *to, err = ParseLength(value); return }
	float := func(to *float64) (err error) { *to, err = number(value); return }
	for _, e := range sides {
		switch name {
		case e.name:
			return length(&s.Inset[e.axis][e.side])
		case "margin-" + e.name:
			return length(&s.Margin[e.axis][e.side])
		case "padding-" + e.name:
			return length(&s.Padding[e.axis][e.side])
		case "border-" + e.name + "-width":
			return length(&s.Border[e.axis][e.side])
		}
	}
	grid := func() *GridStyle {
		if s.Grid == nil {
			s.Grid = &GridStyle{}
		}
		return s.Grid
	}
	switch name {
	case "display":
		s.Display = value
	case "position":
		s.Position = value
	case "box-sizing":
		s.ContentBox = value == "content-box"
	case "direction":
		s.RTL = value == "rtl"
	case "width":
		return length(&s.Size[X])
	case "height":
		return length(&s.Size[Y])
	case "min-width":
		return length(&s.Min[X])
	case "min-height":
		return length(&s.Min[Y])
	case "max-width":
		return length(&s.Max[X])
	case "max-height":
		return length(&s.Max[Y])
	case "overflow-x":
		s.Overflow[X] = value
	case "overflow-y":
		s.Overflow[Y] = value
	case "flex-direction":
		s.Direction = value
	case "flex-wrap":
		if value != "nowrap" && value != "wrap" && value != "wrap-reverse" {
			return fmt.Errorf("layout: flex-wrap does not know '%s'", value)
		}
		s.Wrap = value
	case "flex-grow":
		return float(&s.Grow)
	case "flex-shrink":
		return float(&s.Shrink)
	case "flex-basis":
		return length(&s.Basis)
	case "align-items":
		s.AlignItems = value
	case "align-self":
		s.AlignSelf = value
	case "align-content":
		s.AlignContent = value
	case "justify-items":
		s.JustifyItems = value
	case "justify-self":
		s.JustifySelf = value
	case "justify-content":
		s.JustifyContent = value
	case "column-gap":
		return length(&s.Gap[X])
	case "row-gap":
		return length(&s.Gap[Y])
	case "aspect-ratio":
		if value == "auto" {
			s.Ratio = 0
			return nil
		}
		w, h, two := strings.Cut(strings.TrimPrefix(value, "auto "), "/")
		a, err := number(w)
		b := 1.0
		if err == nil && two {
			b, err = number(h)
		}
		if err != nil {
			return fmt.Errorf("layout: '%s' is no aspect ratio", value)
		}
		if s.Ratio = 0; a > 0 && b > 0 {
			s.Ratio = a / b
		}
	case "order":
		v, err := strconv.Atoi(value)
		s.Order = v
		return err
	case "text-align":
		s.TextAlign = value
	case "grid-template-columns":
		grid().Columns = value
	case "grid-template-rows":
		grid().Rows = value
	case "grid-template-areas":
		grid().Areas = value
	case "grid-auto-columns":
		grid().AutoColumns = value
	case "grid-auto-rows":
		grid().AutoRows = value
	case "grid-auto-flow":
		grid().Flow = value
	case "grid-column-start":
		grid().ColumnStart = value
	case "grid-column-end":
		grid().ColumnEnd = value
	case "grid-row-start":
		grid().RowStart = value
	case "grid-row-end":
		grid().RowEnd = value
	default:
		return fmt.Errorf("layout: the property '%s' is not known", name)
	}
	return nil
}
