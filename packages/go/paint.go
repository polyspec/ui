package a2ui

import (
	"fmt"
	"maps"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/polyspec/ui/packages/go/layout"
)

// A Color is one of sRGB with straight alpha from 0 to 1.
type Color struct {
	R, G, B uint8
	A       float64
}

// Colors gives a color for every name of the tokens, light first and dark second.
type Colors map[string][2]Color

// ParseColor reads #rgb, #rgba, #rrggbb and #rrggbbaa.
func ParseColor(s string) (Color, error) {
	digits := strings.TrimPrefix(s, "#")
	if n := len(digits); n == 3 || n == 4 {
		var b strings.Builder
		for _, c := range digits {
			b.WriteRune(c)
			b.WriteRune(c)
		}
		digits = b.String()
	}
	if len(digits) == 6 {
		digits += "ff"
	}
	v, err := strconv.ParseUint(digits, 16, 32)
	if err != nil || len(digits) != 8 {
		return Color{}, fmt.Errorf("'%s' is no color", s)
	}
	return Color{uint8(v >> 24), uint8(v >> 16), uint8(v >> 8), float64(v&0xff) / 255}, nil
}

// A Box is a place on the screen with the radius of its corners.
type Box struct{ X, Y, W, H, Radius float64 }

// A Run is a part of a text with one look. Ground is the color under it, with no alpha for none.
type Run struct {
	Text          string
	Weight        float64
	Mono          bool
	Color, Ground Color
}

// Words is a text as the engine of the application measures and draws it.
type Words struct {
	Runs       []Run
	Size, Line float64
	Align      string // start, center or end
	Space      string // normal, nowrap or pre-wrap, as white-space in CSS; a word that is wider than its line breaks anywhere
	Ellipsis   bool   // a line that is cut ends with dots
	Struck     bool
	Selectable bool
	Mono       bool // the font of the lines; a run may have another one
	// Cut is how far the line box reaches past the glyph box, above and below, which layout already used; a host ignores it.
	Cut [2]float64
}

// A Canvas is what the application draws with. Everything is in points, and what comes later is over what came before.
type Canvas interface {
	Shadow(box Box)
	Fill(box Box, color Color)
	// Border draws lines inside the edge of the box: top, right, bottom and left.
	Border(box Box, widths [4]float64, color Color, dashed bool)
	// Text draws the words in their line box: the host lays the lines with its text engine from the top of the box, as the engine
	// lays them, with no offset.
	Text(box Box, words *Words)
	// Icon draws the icon of that name in one color; a turning one makes a turn every second.
	Icon(box Box, name string, color Color, turning bool)
	// Image shows the whole picture in the box.
	Image(box Box, source string)
	Field(box Box, p *Piece, words *Words)
	View(box Box, source string)
	// Clip draws only within the box what the function draws.
	Clip(box Box, draw func())
}

// A View is how a person sees the pieces now. A function that is nil is never true.
type View struct {
	Dark    bool
	Themes  map[string]Colors // of the application; a color that a theme leaves out keeps the one around it
	Hovered func(*Piece) bool // the pointer is over the piece
	Focused func(*Piece) bool // the piece, or one in it, takes the keys
	Scroll  func(*Piece) (x, y float64)
}

// Shadow is the one of a floating panel.
var Shadow = struct {
	Y, Blur float64
	Color   Color
}{8, 24, Color{0, 0, 0, 4.0 / 15}}

// keyLine is the width of the line around what takes the keys. Its middle is the edge of the box.
const keyLine = 2

// around is the box with room on each side. Round corners stay round about the same middle, and sharp ones stay sharp.
func (b Box) around(room float64) Box {
	b.X, b.Y, b.W, b.H = b.X-room, b.Y-room, b.W+2*room, b.H+2*room
	if b.Radius > 0 {
		b.Radius += room
	}
	return b
}

// look is a piece as it is seen now.
func (v *View) look(p *Piece) map[string]any {
	css := p.CSS
	for _, state := range []struct {
		on  func(*Piece) bool
		css map[string]any
	}{{v.Hovered, p.Hover}, {v.Focused, p.Focus}} {
		if len(state.css) > 0 && state.on != nil && state.on(p) {
			css = maps.Clone(css)
			maps.Copy(css, state.css)
		}
	}
	return css
}

type painter struct {
	x      *Expander
	view   *View
	canvas Canvas
	colors []Colors       // from the one of the tokens to the theme that counts here
	over   []func() error // what stands over the others of its layer, in their order
}

// Paint draws a placed piece from the outside to the inside, each piece over the one before it and what is placed absolutely over the rest.
func (x *Expander) Paint(p *Piece, n *layout.Node, view *View, canvas Canvas) error {
	d := &painter{x: x, view: view, canvas: canvas, colors: []Colors{x.colors}}
	text, err := d.color("text")
	if err != nil {
		return err
	}
	err = d.layer(func() error { return d.paint(p, n, 0, 0, text, nil, func(draw func()) { draw() }) })
	return err
}

// layer draws something with all that stands over it.
func (d *painter) layer(draw func() error) error {
	outer := d.over
	d.over = nil
	err := draw()
	for _, over := range d.over {
		if err == nil {
			err = over()
		}
	}
	d.over = outer
	return err
}

func (d *painter) color(v any) (Color, error) {
	if o, ok := v.(map[string]any); ok {
		if hue, ok := o["hue"].(float64); ok {
			return d.x.hue[int(hue)], nil
		}
		c, err := d.color(o["color"])
		part, _ := o["part"].(float64)
		c.A *= part
		return c, err
	}
	name, _ := v.(string)
	if name == "none" {
		return Color{}, nil
	}
	for i := len(d.colors) - 1; i >= 0; i-- {
		if c, ok := d.colors[i][name]; ok {
			if d.view.Dark {
				return c[1], nil
			}
			return c[0], nil
		}
	}
	return Color{}, fmt.Errorf("there is no color %s", Canonical(v))
}

// paint draws one piece, with the line that divides it from the piece before it. Clipped draws within all that clips the piece, for what is drawn later.
func (d *painter) paint(p *Piece, n *layout.Node, x, y float64, color Color, divide any, clipped func(draw func())) (err error) {
	css := d.view.look(p)
	if name, ok := css["theme"].(string); ok && name != "" {
		theme, known := d.view.Themes[name]
		if !known {
			return fmt.Errorf("the application has no theme %s", name)
		}
		d.colors = append(d.colors, theme)
		defer func() { d.colors = d.colors[:len(d.colors)-1] }()
		if color, err = d.color("text"); err != nil {
			return err
		}
	}
	return d.seen(p, n, css, x, y, color, divide, clipped)
}

// seen draws a piece with the look that it has now.
func (d *painter) seen(p *Piece, n *layout.Node, css map[string]any, x, y float64, color Color, divide any, clipped func(draw func())) (err error) {
	c := d.canvas
	if v, ok := css["color"]; ok {
		if color, err = d.color(v); err != nil {
			return err
		}
	}
	box := Box{X: x + n.X, Y: y + n.Y, W: n.Width, H: n.Height}
	if corner, ok := css["borderRadius"].(string); ok {
		box.Radius = min(d.x.corner[corner], box.W/2, box.H/2)
	}
	if m, ok := c.(Marker); ok {
		m.Piece(box, p)
	}
	if css["boxShadow"] != nil {
		c.Shadow(box)
	}
	if v, ok := css["background"]; ok {
		ground, err := d.color(v)
		if err != nil {
			return err
		}
		if ground.A > 0 {
			c.Fill(box, ground)
		}
	}
	switch p.Kind {
	case "text", "field":
		words, err := d.words(p, css, color)
		if err != nil {
			return err
		}
		if p.Kind == "text" {
			words.Cut = n.Trim
			c.Text(Box{X: box.X, Y: box.Y - n.Trim[0], W: box.W, H: box.H + n.Trim[0] + n.Trim[1], Radius: box.Radius}, words)
		} else {
			c.Field(box, p, words)
		}
	case "icon":
		name, _ := p.Content["icon"].(string)
		c.Icon(box, name, color, css["animation"] != nil)
	case "image":
		source, _ := p.Content["image"].(string)
		c.Image(box, source)
	case "view":
		source, _ := p.Content["view"].(string)
		c.View(box, source)
	}
	inside := func() { err = d.inside(p, n, css, box, color, divide, clipped) }
	if v, ok := css["overflow"].(string); ok && v != "visible" {
		outer := clipped
		clipped = func(draw func()) { outer(func() { c.Clip(box, draw) }) }
		c.Clip(box, inside)
	} else {
		inside()
	}
	if err != nil {
		return err
	}
	if list, ok := css["borderWidth"].([]any); ok {
		var widths [4]float64
		for i := range min(4, len(list)) {
			widths[i], _ = list[i].(float64)
		}
		line, err := d.color(css["borderColor"])
		if err != nil {
			return err
		}
		if widths != [4]float64{} {
			c.Border(box, widths, line, css["borderStyle"] == "dashed")
		}
	}
	if css["outline"] != nil {
		mark, err := d.color("focus")
		if err != nil {
			return err
		}
		mark.A *= 0.5
		c.Border(box.around(keyLine/2), [4]float64{keyLine, keyLine, keyLine, keyLine}, mark, false)
	}
	return nil
}

// A division is the color of the lines between the children, and whether they lie between rows.
type division struct {
	color  any
	across bool
}

func (d *painter) inside(p *Piece, n *layout.Node, css map[string]any, box Box, color Color, divide any, clipped func(draw func())) error {
	if line, ok := divide.(division); ok {
		c, err := d.color(line.color)
		if err != nil {
			return err
		}
		if line.across {
			d.canvas.Fill(Box{X: box.X, Y: box.Y, W: box.W, H: 1}, c)
		} else {
			d.canvas.Fill(Box{X: box.X, Y: box.Y, W: 1, H: box.H}, c)
		}
	}
	x, y := box.X, box.Y
	if d.view.Scroll != nil {
		dx, dy := d.view.Scroll(p)
		x, y = x-dx, y-dy
	}
	for i, child := range p.Children {
		at := n.Children[i]
		if child.CSS["position"] == "absolute" {
			colors := append([]Colors(nil), d.colors...)
			d.over = append(d.over, func() (err error) {
				inner := *d
				inner.colors = colors
				clipped(func() {
					err = inner.layer(func() error { return inner.paint(child, at, x, y, color, nil, func(draw func()) { draw() }) })
				})
				return err
			})
			continue
		}
		var line any
		if v := css["divide"]; v != nil && i > 0 {
			line = division{v, css["flexDirection"] != "row"}
		}
		if err := d.paint(child, at, x, y, color, line, clipped); err != nil {
			return err
		}
	}
	return nil
}

// words gives the text of a piece without its colors, which a measurement does not need.
func (x *Expander) words(p *Piece) *Words {
	css := p.CSS
	step, _ := css["textStyle"].(string)
	w := &Words{Size: x.text[step][0], Line: x.text[step][1], Align: "start", Space: "normal", Ellipsis: css["textOverflow"] == "ellipsis", Struck: css["textDecoration"] == "line-through", Selectable: css["userSelect"] == "text"}
	if v, ok := css["textAlign"].(string); ok {
		w.Align = v
	}
	if v, ok := css["whiteSpace"].(string); ok {
		w.Space = v
	}
	emphasis, ok := css["fontWeight"].(string)
	if !ok {
		emphasis = "regular"
	}
	whole := Run{Weight: x.weight[emphasis], Mono: css["fontFamily"] == "mono"}
	w.Mono = whole.Mono
	if v := p.Content["text"]; v != nil {
		whole.Text = text(v)
	}
	if secret, _ := p.Content["secret"].(bool); secret {
		whole.Text = strings.Repeat("•", utf8.RuneCountInString(whole.Text))
	}
	runs, _ := p.Content["runs"].([]any)
	for _, v := range runs {
		part, _ := v.(map[string]any)
		run := whole
		if v := part["text"]; v != nil {
			run.Text = text(v)
		}
		if holds(part["strong"]) {
			run.Weight = x.weight["strong"]
		}
		run.Mono = run.Mono || holds(part["code"])
		w.Runs = append(w.Runs, run)
	}
	if runs == nil {
		w.Runs = []Run{whole}
	}
	return w
}

func (d *painter) words(p *Piece, css map[string]any, color Color) (*Words, error) {
	seen := *p
	seen.CSS = css
	w := d.x.words(&seen)
	runs, _ := p.Content["runs"].([]any)
	if p.Kind == "field" && w.Runs[0].Text == "" && p.Content["placeholder"] != nil {
		w.Runs[0].Text = text(p.Content["placeholder"])
		runs, color = nil, Color{}
		var err error
		if color, err = d.color("muted"); err != nil {
			return nil, err
		}
	}
	for i := range w.Runs {
		w.Runs[i].Color = color
		if i >= len(runs) {
			continue
		}
		part, _ := runs[i].(map[string]any)
		for _, word := range []struct {
			name, color string
			to          *Color
		}{{"url", "accent", &w.Runs[i].Color}, {"code", "sunken", &w.Runs[i].Ground}} {
			if holds(part[word.name]) {
				c, err := d.color(word.color)
				if err != nil {
					return nil, err
				}
				*word.to = c
			}
		}
	}
	return w, nil
}
