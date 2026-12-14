package a2ui

import (
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
)

// A Piece is one of box, text, icon, field, image and view with its values read: what a drawing function gets.
type Piece struct {
	Kind string
	// At is the element that the piece is of: its "id", or the way to it from the one that holds it, such as /children/0.
	At  string
	CSS map[string]any
	// Hover and Focus hold what changes while the pointer is over the piece, and while it takes the keys.
	Hover, Focus map[string]any
	Content      map[string]any
	Children     []*Piece
}

// Text is the words of a text or a field, as they are drawn: those of a number too. A piece without words has none.
func (p *Piece) Text() string {
	if p.Content["text"] == nil {
		return ""
	}
	return text(p.Content["text"])
}

// An Element is a component of a screen with the values of its properties: {"component": "Text", "props": {"text": "a"}, "weight": 1}.
// A property of components holds elements.
type Element = map[string]any

type template struct {
	Piece, Each, Slot string
	CSS, When         map[string]any
	Variants          []struct{ When, CSS map[string]any }
	Children          []*template
	content           map[string]any
}

func (t *template) UnmarshalJSON(data []byte) error {
	type plain template
	if err := json.Unmarshal(data, (*plain)(t)); err != nil {
		return err
	}
	var all map[string]any
	if err := json.Unmarshal(data, &all); err != nil {
		return err
	}
	for _, name := range contents {
		if v, ok := all[name]; ok {
			if t.content == nil {
				t.content = map[string]any{}
			}
			t.content[name] = v
		}
	}
	return nil
}

type recipe struct {
	Props map[string]struct {
		Values  []any
		Default any
	}
	Root *template
}

// contents is the content of a piece, without what decides about the piece itself.
var contents = []string{"text", "runs", "icon", "image", "view", "placeholder", "name", "rows", "secret", "set", "role", "label", "checked", "value", "press", "drag", "number", "enter", "done", "escape"}

// An Expander turns the elements of a screen into pieces. It reads only its input, so equal input gives equal pieces.
type Expander struct {
	components map[string]*recipe
	text       map[string][2]float64 // the size and the height of a line of every step
	corner     map[string]float64
	weight     map[string]float64
	colors     Colors
	hue        []Color
	room       room
}

// A room holds the lengths of the behavior: where a layer stands, and how far an arrow moves.
type room struct {
	Layer struct{ Gap, Edge float64 }
	Move  struct{ Arrow, Scroll float64 }
}

// NewExpander reads the contracts components.json and tokens.json.
func NewExpander(components, tokens []byte) (*Expander, error) {
	x := &Expander{}
	if err := json.Unmarshal(components, &x.components); err != nil {
		return nil, fmt.Errorf("components: %w", err)
	}
	var t struct {
		Hue            []string
		OnHue          string
		Text           map[string][2]float64
		Corner, Weight map[string]float64
		Color          map[string]struct{ Light, Dark string }
	}
	if err := json.Unmarshal(tokens, &t); err != nil {
		return nil, fmt.Errorf("tokens: %w", err)
	}
	if err := json.Unmarshal(tokens, &x.room); err != nil {
		return nil, fmt.Errorf("tokens: %w", err)
	}
	if len(t.Hue) == 0 {
		return nil, fmt.Errorf("tokens: there is no hue")
	}
	x.text, x.corner, x.weight, x.colors = t.Text, t.Corner, t.Weight, Colors{}
	var wrong error
	read := func(s string) Color {
		c, err := ParseColor(s)
		if err != nil && wrong == nil {
			wrong = fmt.Errorf("tokens: %w", err)
		}
		return c
	}
	for name, c := range t.Color {
		x.colors[name] = [2]Color{read(c.Light), read(c.Dark)}
	}
	x.colors["onHue"] = [2]Color{read(t.OnHue), read(t.OnHue)}
	for _, s := range t.Hue {
		x.hue = append(x.hue, read(s))
	}
	if wrong != nil {
		return nil, wrong
	}
	return x, nil
}

type scope struct {
	name, at    string
	props, item map[string]any
}

// holds tells whether a value says something.
func holds(v any) bool {
	switch x := v.(type) {
	case nil:
		return false
	case bool:
		return x
	case string:
		return x != ""
	case []any:
		return len(x) > 0
	}
	return true
}

// Expand gives the piece of an element.
func (x *Expander) Expand(element Element) (*Piece, error) { return x.expand(element, "") }

func (x *Expander) expand(element Element, at string) (*Piece, error) {
	if id, ok := element["id"].(string); ok {
		at = id
	}
	name, _ := element["component"].(string)
	c := x.components[name]
	if c == nil {
		return nil, fmt.Errorf("no component %s", name)
	}
	props := map[string]any{}
	for k, p := range c.Props {
		props[k] = p.Default
	}
	given, _ := element["props"].(map[string]any)
	for k, v := range given {
		p, ok := c.Props[k]
		if !ok {
			return nil, fmt.Errorf("%s has no property %s", name, k)
		}
		if v == nil {
			continue
		}
		if p.Values != nil && !slices.ContainsFunc(p.Values, func(w any) bool { return equal(v, w) }) {
			return nil, fmt.Errorf("%s.%s is not one of %v: %v", name, k, p.Values, v)
		}
		props[k] = v
	}
	pieces, err := x.pieces(c.Root, &scope{name: name, at: at, props: props})
	if err != nil {
		return nil, err
	}
	if len(pieces) == 0 {
		return nil, fmt.Errorf("%s shows nothing", name)
	}
	if w, _ := element["weight"].(float64); w != 0 {
		pieces[0].CSS["flexGrow"], pieces[0].CSS["flexBasis"], pieces[0].CSS["minWidth"] = w, 0.0, 0.0
	}
	return pieces[0], nil
}

func (x *Expander) pieces(t *template, s *scope) ([]*Piece, error) {
	if t.Each != "" && s.item == nil {
		var out []*Piece
		items, _ := s.props[t.Each].([]any)
		for _, v := range items {
			own, _ := v.(map[string]any)
			item := make(map[string]any, len(own)+1)
			maps.Copy(item, own)
			item["selected"] = own["value"] != nil && equal(own["value"], s.props["value"])
			ps, err := x.pieces(t, &scope{s.name, s.at, s.props, item})
			if err != nil {
				return nil, err
			}
			out = append(out, ps...)
		}
		return out, nil
	}
	if !s.matches(t.When, "") {
		return nil, nil
	}
	if t.Piece == "slot" {
		given, many := s.props[t.Slot].([]any)
		if v := s.props[t.Slot]; !many && v != nil {
			given = []any{v}
		}
		css, err := x.css(nil, t.CSS, s)
		if err != nil {
			return nil, err
		}
		out := make([]*Piece, 0, len(given))
		for i, v := range given {
			element, _ := v.(map[string]any)
			at := s.at + "/" + t.Slot
			if many {
				at += "/" + strconv.Itoa(i)
			}
			p, err := x.expand(element, at)
			if err != nil {
				return nil, err
			}
			maps.Copy(p.CSS, css)
			out = append(out, p)
		}
		return out, nil
	}
	css, err := x.look(t, s, "")
	if err != nil {
		return nil, err
	}
	p := &Piece{Kind: t.Piece, At: s.at, CSS: css}
	for _, state := range []struct {
		name string
		to   *map[string]any
	}{{"hover", &p.Hover}, {"focus", &p.Focus}} {
		other, err := x.look(t, s, state.name)
		if err != nil {
			return nil, err
		}
		maps.DeleteFunc(other, func(word string, v any) bool { return equal(v, css[word]) })
		if len(other) > 0 {
			*state.to = other
		}
	}
	for name, source := range t.content {
		v, err := x.content(source, s)
		if err != nil {
			return nil, err
		}
		if holds(v) || v == false {
			if p.Content == nil {
				p.Content = map[string]any{}
			}
			p.Content[name] = v
		}
	}
	behave(p.Content, s)
	for _, child := range t.Children {
		ps, err := x.pieces(child, s)
		if err != nil {
			return nil, err
		}
		p.Children = append(p.Children, ps...)
	}
	return []*Piece{p}, nil
}

// behave reads what a press writes, so a host only writes it. What is disabled takes nothing.
func behave(content map[string]any, s *scope) {
	if s.props["disabled"] == true && (content["press"] != nil || content["drag"] != nil || content["set"] != nil) {
		for _, name := range []string{"press", "drag", "set", "enter", "done"} {
			delete(content, name)
		}
		content["disabled"] = true
	}
	press, _ := content["press"].(map[string]any)
	set, ok := press["set"].(string)
	if !ok || press["open"] != nil {
		return
	}
	now, _ := s.props[set].(float64)
	var to any
	if add, ok := press["add"].(float64); ok {
		n := tidy(now + add)
		if most, ok := press["max"].(float64); ok {
			n = min(n, most)
		}
		to = n
	} else if take, ok := press["take"].(float64); ok {
		n := tidy(now - take)
		if least, ok := press["min"].(float64); ok {
			n = max(n, least)
		}
		to = n
	} else if press["to"] == "not" {
		to = !holds(s.props[set])
	} else {
		return
	}
	content["press"] = map[string]any{"set": set, "to": to}
}

// tidy gives a number without what adding parts of two leaves behind its sixth digit.
func tidy(n float64) float64 { return math.Floor(n*1e6+0.5) / 1e6 }

func (x *Expander) look(t *template, s *scope, state string) (map[string]any, error) {
	out, err := x.css(nil, t.CSS, s)
	for _, v := range t.Variants {
		if err != nil {
			return nil, err
		}
		if s.matches(v.When, state) {
			out, err = x.css(out, v.CSS, s)
		}
	}
	return out, err
}

func (s *scope) matches(when map[string]any, state string) bool {
	for key, wanted := range when {
		if key == "state" {
			if wanted != state {
				return false
			}
			continue
		}
		v := s.props[key]
		if len(key) > 5 && key[:5] == "item." {
			v = s.item[key[5:]]
		}
		ok := false
		switch w := wanted.(type) {
		case bool:
			ok = holds(v) == w
		case map[string]any:
			n, number := v.(float64)
			above, _ := w["above"].(float64)
			ok = number && n > above
		case []any:
			ok = slices.ContainsFunc(w, func(one any) bool { return equal(v, one) })
		default:
			ok = equal(v, wanted)
		}
		if !ok {
			return false
		}
	}
	return true
}

func (x *Expander) css(out, css map[string]any, s *scope) (map[string]any, error) {
	if out == nil {
		out = make(map[string]any, len(css))
	}
	for word, v := range css {
		read, err := x.read(v, s)
		if err != nil {
			return nil, err
		}
		if read != nil {
			out[word] = read
		}
	}
	return out, nil
}

// read gives the value of one word of a look.
func (x *Expander) read(v any, s *scope) (any, error) {
	o, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	if name, ok := o["prop"].(string); ok {
		if to, ok := o["map"].(map[string]any); ok {
			return x.read(to[text(s.props[name])], s)
		}
		return s.props[name], nil
	}
	if name, ok := o["item"].(string); ok {
		return s.item[name], nil
	}
	if color, ok := o["color"]; ok {
		c, err := x.read(color, s)
		if err != nil {
			return nil, err
		}
		part, err := x.read(o["part"], s)
		return map[string]any{"color": c, "part": part}, err
	}
	if _, ok := o["part"]; ok {
		var n [3]float64
		for i, end := range []struct {
			name    string
			missing float64
		}{{"part", 0}, {"from", 0}, {"to", 1}} {
			v, err := x.read(o[end.name], s)
			if err != nil {
				return nil, err
			}
			if n[i], ok = v.(float64); !ok || math.IsInf(n[i], 0) || math.IsNaN(n[i]) {
				n[i] = end.missing
			}
		}
		share := 0.0
		if n[2] > n[1] {
			share = min(1, max(0, (n[0]-n[1])/(n[2]-n[1])))
		}
		if holds(o["rest"]) {
			share = 1 - share
		}
		return map[string]any{"share": share}, nil
	}
	if seed, ok := o["hue"]; ok {
		v, err := x.read(seed, s)
		sum := 0
		if v != nil {
			for _, c := range text(v) {
				sum += int(c)
			}
		}
		return map[string]any{"hue": float64(sum % len(x.hue))}, err
	}
	if each, ok := o["repeat"]; ok {
		v, err := x.read(each, s)
		return map[string]any{"repeat": v}, err
	}
	return nil, fmt.Errorf("%s: %s is no value of a look", s.name, Canonical(v))
}

// content reads the content of a piece: values at any depth, and for a list the first one that holds something.
func (x *Expander) content(v any, s *scope) (any, error) {
	if list, ok := v.([]any); ok {
		for _, w := range list {
			if read, err := x.content(w, s); err != nil || holds(read) {
				return read, err
			}
		}
		return nil, nil
	}
	o, ok := v.(map[string]any)
	if !ok {
		return v, nil
	}
	if o["prop"] != nil || o["item"] != nil {
		return x.read(v, s)
	}
	if name, ok := o["chosen"].(string); ok {
		options, _ := s.props["options"].([]any)
		for _, one := range options {
			if option, _ := one.(map[string]any); equal(option["value"], s.props["value"]) {
				return option[name], nil
			}
		}
		return nil, nil
	}
	if name, ok := o["when"].(string); ok && !holds(s.props[name]) {
		return nil, nil
	}
	out := make(map[string]any, len(o))
	for key, w := range o {
		if key == "when" {
			continue
		}
		read, err := x.content(w, s)
		if err != nil {
			return nil, err
		}
		if read != nil {
			out[key] = read
		}
	}
	if _, acts := o["action"]; acts && !holds(out["action"]) {
		return nil, nil
	}
	return out, nil
}
