package a2ui

import (
	"fmt"
	"math"
	"strings"

	"github.com/polyspec/ui/packages/go/layout"
)

// Measure gives the size of a text for a width, its first baseline and the height of its capitals over that baseline, all
// as its lines of Words.Line stand. The width is infinite when the text may take all that it wants, and 0 when it must be
// as narrow as it can. The engine that draws the words measures them.
type Measure func(words *Words, width float64) (w, h, baseline, capital float64)

// painted are the words of a look that move nothing.
var painted = map[string]bool{"anchor": true, "animation": true, "background": true, "borderColor": true, "borderRadius": true, "borderStyle": true, "borderWidth": true, "boxShadow": true, "color": true, "cursor": true, "divide": true, "fontFamily": true, "fontWeight": true, "outline": true, "textDecoration": true, "textOverflow": true, "theme": true, "userSelect": true, "whiteSpace": true}

var sides = [4]string{"top", "right", "bottom", "left"}

// Place gives the boxes of a piece: a node for every piece, in the same order, for layout.Compute. Every word goes to the layout as CSS has it.
func (x *Expander) Place(p *Piece, measure Measure) (*layout.Node, error) {
	n := &layout.Node{Style: layout.Initial()}
	s := &n.Style
	s.Position = "relative"
	step, _ := p.CSS["textStyle"].(string)
	line := x.text[step][1]
	px := func(v float64) layout.Length { return layout.Length{Unit: layout.Px, Value: v} }
	switch p.Kind {
	case "box":
		s.Display = "flex"
	case "text":
		words := x.words(p)
		n.Measure = func(width float64) (float64, float64, float64) {
			w, h, baseline, capital := measure(words, width)
			if h == 0 {
				n.Trim = [2]float64{}
				return math.Ceil(w*64) / 64, 0, 0 // a text without a line has nothing to trim
			}
			// Every text is trimmed as CSS text-box: trim-both cap alphabetic trims it: its box starts at the capitals of the
			// first line and ends at the baseline of the last, so what holds it places the letters, not their lines.
			lines := max(1, math.Round(h/line))
			n.Trim = [2]float64{baseline - capital, h - (baseline + (lines-1)*line)}
			// A length of browsers is a step of 1/64: the width rounds up, as a box that is narrower than its words would cut them, the
			// trimmed height to the nearest step.
			return math.Ceil(w*64) / 64, math.Round((h-n.Trim[0]-n.Trim[1])*64) / 64, capital
		}
		s.Max[layout.X] = layout.Length{Unit: layout.Percent, Value: 1}
	case "field":
		rows, _ := p.Content["rows"].(float64)
		if p.Content["secret"] == true {
			rows = 1 // only a field of one line hides its letters
		}
		s.Size = [2]layout.Length{px(40), px(line * max(1, rows))}
	case "icon":
		s.Shrink = 0
	}
	set := func(word string, v any) error {
		text, ok := v.(string)
		if n, number := v.(float64); number {
			text, ok = Number(n), true
			if word != "flex-grow" && word != "flex-shrink" {
				text += "px"
			}
		}
		if !ok {
			return fmt.Errorf("%s: %s is no value of CSS", word, Canonical(v))
		}
		return s.Set(word, text)
	}
	for word, v := range p.CSS {
		var err error
		o, _ := v.(map[string]any)
		switch word {
		case "textStyle":
		case "size":
			if err = set("width", v); err == nil {
				err = set("height", v)
			}
		case "gap":
			if err = set("column-gap", v); err == nil {
				err = set("row-gap", v)
			}
		case "overflow":
			a, b, two := strings.Cut(text(v), " ")
			if !two {
				b = a
			}
			s.Overflow = [2]string{a, b}
		case "padding", "inset":
			list, _ := v.([]any)
			for i, side := range sides {
				if word == "padding" {
					side = "padding-" + side
				}
				if i < len(list) && err == nil {
					err = set(side, list[i])
				}
			}
		case "gridTemplateColumns":
			err = s.Set("grid-template-columns", "repeat(auto-fill,minmax("+text(o["repeat"])+"px,1fr))")
		case "flexGrow", "width":
			share, shared := o["share"].(float64)
			switch {
			case !shared:
				err = set(kebab(word), v)
			case word == "width":
				s.Size[layout.X] = layout.Length{Unit: layout.Percent, Value: share}
			default:
				s.Shrink, s.Basis, s.Min[layout.X] = 1, px(0), px(0)
				err = set("flex-grow", share)
			}
		default:
			if !painted[word] {
				err = set(kebab(word), v)
			}
		}
		if err != nil {
			return nil, err
		}
	}
	for _, child := range p.Children {
		c, err := x.Place(child, measure)
		if err != nil {
			return nil, err
		}
		n.Children = append(n.Children, c)
	}
	return n, nil
}

func kebab(word string) string {
	var b strings.Builder
	for _, c := range word {
		if c >= 'A' && c <= 'Z' {
			b.WriteByte('-')
			c += 'a' - 'A'
		}
		b.WriteRune(c)
	}
	return b.String()
}
