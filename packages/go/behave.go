package a2ui

import (
	"maps"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// An Act is what a person did to an element: the property Set gets the value To, or Action runs when Set is empty. The application does it
// and shows the screen again.
type Act struct {
	At, Set    string
	To, Action any
	// Held tells that the drag goes on, so the value may still change.
	Held bool
}

// keyed is what a key or a press does: another piece takes the keys, something happens, a list of options opens, or the layer on top is left.
type keyed struct {
	focus, open *Piece
	act         *Act
	leave       bool
}

func valueOf(p *Piece, name string) map[string]any {
	o, _ := p.Content[name].(map[string]any)
	return o
}

func numberOr(v any, missing float64) float64 {
	if n, ok := v.(float64); ok {
		return n
	}
	return missing
}

// lift takes what stands over the page out of its place and puts it after the page, in its order.
func lift(main *Piece) *Piece {
	var over []*Piece
	var walk func(p *Piece)
	walk = func(p *Piece) {
		p.Children = slices.DeleteFunc(p.Children, func(c *Piece) bool {
			if _, up := c.CSS["anchor"]; up {
				over = append(over, c)
				return true
			}
			walk(c)
			return false
		})
	}
	walk(main)
	for i := 0; i < len(over); i++ { // one that stands over the page may hold the next one
		walk(over[i])
	}
	main.CSS["flexGrow"], main.CSS["minHeight"] = 1.0, 0.0
	return &Piece{Kind: "box", At: "page", CSS: map[string]any{"flexDirection": "column", "alignItems": "stretch", "width": "100%", "height": "100%"}, Children: append([]*Piece{main}, over...)}
}

// layers are the parts of a page that take the keys, the top one last. A tooltip takes none.
func layers(page *Piece) []*Piece {
	return slices.DeleteFunc(slices.Clone(page.Children), func(p *Piece) bool { return p.Content["role"] == "tooltip" })
}

// options is the list of the options of a piece that opens one, as a layer. Every option writes the value of the element of that piece.
func (x *Expander) options(opener *Piece, element Element, width float64) (*Piece, error) {
	press := valueOf(opener, "press")
	open, _ := press["open"].(string)
	set, _ := press["set"].(string)
	props, _ := element["props"].(map[string]any)
	all, _ := props[open].([]any)
	now, items := props[set], []any{}
	for _, v := range all {
		o, _ := v.(map[string]any)
		title := o["label"]
		if title == nil {
			title = o["value"]
		}
		items = append(items, Element{"component": "Item", "props": map[string]any{"title": text(title), "icon": o["icon"], "selected": o["value"] != nil && equal(o["value"], now)}})
	}
	child := Element{"component": "Column", "props": map[string]any{"children": items}}
	// The list is a part of the element, and not of the data of its row.
	at := opener.At + "/" + open
	if id, row, ok := strings.Cut(opener.At, "@"); ok {
		at = id + "/" + open + "@" + row
	}
	list, err := x.expand(Element{"component": "Popover", "props": map[string]any{"anchor": opener.At, "name": props["name"], "child": child}}, at)
	if err != nil {
		return nil, err
	}
	list.CSS["minWidth"] = width
	if list.Content == nil {
		list.Content = map[string]any{}
	}
	list.Content["role"] = "listbox"
	for i, item := range list.Children[0].Children {
		o, _ := all[i].(map[string]any)
		item.At, item.CSS["cursor"] = opener.At, "pointer"
		item.Content["role"], item.Content["checked"], item.Content["value"], item.Content["press"] = "option", equal(o["value"], now), o["value"], map[string]any{"set": set, "to": o["value"]}
	}
	return list, nil
}

// takes tells whether a piece takes the keys.
func takes(p *Piece) bool {
	return p.Content["press"] != nil || p.Content["drag"] != nil || p.Content["set"] != nil
}

// members are the pieces of one kind beside each other. They are one stop, and the arrows go from one to the next.
func members(holder *Piece) []*Piece {
	var all []*Piece
	for _, c := range holder.Children {
		if role, _ := c.Content["role"].(string); takes(c) && (role == "radio" || role == "tab" || role == "option" || role == "listitem") {
			all = append(all, c)
		}
	}
	if len(all) < 2 {
		return nil
	}
	return all
}

func holdsPiece(p, wanted *Piece) bool {
	return p == wanted || slices.ContainsFunc(p.Children, func(c *Piece) bool { return holdsPiece(c, wanted) })
}

// leaves says whether a Tab goes beyond the last stop of a page, or beyond the first one.
func leaves(page, focus *Piece, key string, shift bool) bool {
	all := layers(page)
	if key != "Tab" || len(all) != 1 {
		return false
	}
	list := stops(all[0], focus)
	if len(list) == 0 {
		return true
	}
	if shift {
		return focus == list[0]
	}
	return focus == list[len(list)-1]
}

// stops are the pieces that the Tab key reaches, in their order.
func stops(top, focus *Piece) []*Piece {
	var out []*Piece
	var walk func(p *Piece)
	walk = func(p *Piece) {
		if takes(p) {
			out = append(out, p)
		}
		group := members(p)
		var chosen *Piece
		for _, is := range []func(*Piece) bool{func(m *Piece) bool { return focus != nil && holdsPiece(m, focus) }, func(m *Piece) bool { return m.Content["checked"] == true }, func(*Piece) bool { return true }} {
			if i := slices.IndexFunc(group, is); i >= 0 && chosen == nil {
				chosen = group[i]
			}
		}
		for _, c := range p.Children {
			if c == chosen || !slices.Contains(group, c) {
				walk(c)
			}
		}
	}
	walk(top)
	return out
}

// first is the piece that takes the keys when a layer opens: the chosen option, else the first field, else the first stop.
func first(top *Piece) *Piece {
	all := stops(top, nil)
	for _, is := range []func(*Piece) bool{func(p *Piece) bool { return p.Content["role"] == "option" }, func(p *Piece) bool { return p.Kind == "field" }, func(*Piece) bool { return true }} {
		if i := slices.IndexFunc(all, is); i >= 0 {
			return all[i]
		}
	}
	return nil
}

func rowOf(top, focus *Piece) []*Piece {
	all := members(top)
	if slices.Contains(all, focus) {
		return all
	}
	for _, c := range top.Children {
		if found := rowOf(c, focus); found != nil {
			return found
		}
	}
	return nil
}

func actionOf(p *Piece, name string) *Act {
	if v := valueOf(p, name)["action"]; v != nil {
		return &Act{At: p.At, Action: v}
	}
	return nil
}

// pressed is what a press of a piece does.
func pressed(p *Piece) keyed {
	v := valueOf(p, "press")
	if v == nil {
		return keyed{}
	}
	if v["open"] != nil {
		return keyed{open: p}
	}
	if set, ok := v["set"].(string); ok {
		return keyed{act: &Act{At: p.At, Set: set, To: v["to"]}}
	}
	return keyed{act: &Act{At: p.At, Action: v["action"]}}
}

var isNumber = regexp.MustCompile(`^\s*-?\d+(\.\d+)?\s*$`)

// written is what the words of a field write when the field is left or Enter is pressed: a field of a number writes only a number, within its ends.
func written(p *Piece, words string) *Act {
	ends := valueOf(p, "number")
	if ends == nil || !isNumber.MatchString(words) {
		return nil
	}
	n, _ := strconv.ParseFloat(strings.TrimSpace(words), 64)
	to := max(min(tidy(n), numberOr(ends["max"], math.Inf(1))), numberOr(ends["min"], math.Inf(-1)))
	if to == p.Content["text"] {
		return nil
	}
	set, _ := p.Content["set"].(string)
	return &Act{At: p.At, Set: set, To: to}
}

// dragTo writes the value of a drag, unless it is the one of before.
func dragTo(p *Piece, to float64, before any, held bool) *Act {
	if to == before {
		return nil
	}
	set, _ := valueOf(p, "drag")["set"].(string)
	return &Act{At: p.At, Set: set, To: to, Held: held}
}

// bounded is the value of a drag within its ends.
func bounded(d map[string]any, to float64) float64 {
	if d["axis"] != nil {
		return tidy(max(0, to))
	}
	return tidy(max(min(to, numberOr(d["max"], 100)), numberOr(d["min"], 0)))
}

// dragged is the value that a drag gives, and false for none. From and now are places of the pointer, value is the value at its start, and knob is the part of the length that goes along.
func dragged(p *Piece, x, w, knob float64, from, now [2]float64, value float64) (float64, bool) {
	d := valueOf(p, "drag")
	if d["axis"] != nil {
		i := 1
		if d["axis"] == "vertical" {
			i = 0
		}
		return bounded(d, value+now[i]-from[i]), true
	}
	low, high, step, room := numberOr(d["min"], 0), numberOr(d["max"], 100), numberOr(d["step"], 1), w-knob
	if high <= low || room <= 0 {
		return 0, false
	}
	at := max(0, min(1, (now[0]-x-knob/2)/room)) * (high - low)
	if step > 0 {
		at = math.Floor(at/step+0.5) * step
	}
	return bounded(d, low+at), true
}

var arrows = map[string]float64{"ArrowRight": 1, "ArrowDown": 1, "ArrowLeft": -1, "ArrowUp": -1}

// keyOf is what a key does to a page, and whether it is a key of the kit at all.
func keyOf(page, focus *Piece, key string, shift bool, arrow float64) (keyed, bool) {
	all := layers(page)
	if len(all) == 0 {
		return keyed{}, false
	}
	top := all[len(all)-1]
	if focus != nil && !holdsPiece(top, focus) {
		focus = nil
	}
	switch {
	case key == "Escape":
		return keyed{leave: true, act: actionOf(top, "escape")}, len(all) > 1
	case key == "Tab":
		list := stops(top, focus)
		if len(list) == 0 {
			return keyed{}, true
		}
		i := slices.Index(list, focus)
		if !shift {
			return keyed{focus: list[(i+1)%len(list)]}, true
		}
		if i <= 0 {
			i = len(list)
		}
		return keyed{focus: list[i-1]}, true
	case focus == nil:
		return keyed{}, false
	case focus.Kind == "field":
		if act := actionOf(focus, "enter"); act != nil && key == "Enter" && !shift {
			return keyed{act: act}, true
		}
		return keyed{}, false
	case key == "Enter" || key == " ":
		return pressed(focus), valueOf(focus, "press") != nil
	}
	by := arrows[key]
	if by == 0 && key != "Home" && key != "End" {
		return keyed{}, false
	}
	if d := valueOf(focus, "drag"); d != nil {
		to, across := numberOr(d["value"], 0), key == "ArrowLeft" || key == "ArrowRight"
		switch {
		case d["axis"] != nil:
			if by == 0 || across != (d["axis"] == "vertical") {
				return keyed{}, false
			}
			to += by * arrow
		case key == "Home":
			to = numberOr(d["min"], 0)
		case key == "End":
			to = numberOr(d["max"], 100)
		case across:
			to += by * numberOr(d["step"], 1)
		default:
			to -= by * numberOr(d["step"], 1)
		}
		return keyed{act: dragTo(focus, bounded(d, to), d["value"], false)}, true
	}
	if list := rowOf(top, focus); list != nil {
		i := slices.Index(list, focus) + int(by)
		if key == "Home" {
			i = 0
		} else if key == "End" {
			i = len(list) - 1
		}
		next := list[max(0, min(len(list)-1, i))]
		if next == focus {
			return keyed{}, true
		}
		did := keyed{}
		if next.Content["role"] == "radio" {
			did = pressed(next)
		}
		did.focus = next
		return did, true
	}
	return keyed{open: focus}, (key == "ArrowDown" || key == "ArrowUp") && valueOf(focus, "press")["open"] != nil
}

// beside is where a layer stands: under what opened it, over it where only there is room, and within the page. In whole points.
func beside(anchor Box, w, h float64, page Box, gap, edge float64) (x, y float64) {
	under, over := anchor.Y+anchor.H+gap, anchor.Y-gap-h
	if under+h > page.Y+page.H-edge && over >= page.Y+edge {
		under = over
	}
	keep := func(v, own, from, all float64) float64 { return whole(max(min(v, from+all-edge-own), from+edge)) }
	return keep(anchor.X, w, page.X, page.W), keep(under, h, page.Y, page.H)
}

// reveal is how far a holder scrolls on one axis until all of a thing is seen, or as much as finds room: not at all, or to the nearer edge.
func reveal(at, size, from, room float64) float64 {
	before, after := at-from, at+size-from-room
	if before >= 0 && after <= 0 || before <= 0 && after >= 0 {
		return 0
	}
	if (before < 0) == (size <= room) {
		return before
	}
	return after
}

// middle is how far a holder scrolls on one axis until a caret is seen: not at all while all of it is seen, else until it stands in the
// middle of the holder, as Chrome brings a caret into sight.
func middle(at, size, from, room float64) float64 {
	if before, after := at-from, at+size-from-room; before >= 0 && after <= 0 {
		return 0
	}
	return at + size/2 - from - room/2
}

// find is the element at a place of the screen, as a piece names it.
func find(v any, here, at string) Element {
	element, ok := v.(map[string]any)
	if _, is := element["component"]; !ok || !is {
		return nil
	}
	if id, ok := element["id"].(string); ok {
		here = id
	}
	if here == at {
		return element
	}
	props, _ := element["props"].(map[string]any)
	for _, name := range slices.Sorted(maps.Keys(props)) {
		list, many := props[name].([]any)
		if !many {
			if found := find(props[name], here+"/"+name, at); found != nil {
				return found
			}
		}
		for i, c := range list {
			if found := find(c, here+"/"+name+"/"+strconv.Itoa(i), at); found != nil {
				return found
			}
		}
	}
	return nil
}

// steps is how far a key scrolls in x and in y a piece of a height.
func steps(key string, height, step float64) (x, y float64) {
	const all = 1e9
	switch key {
	case "ArrowLeft":
		return -step, 0
	case "ArrowRight":
		return step, 0
	case "ArrowUp":
		return 0, -step
	case "ArrowDown":
		return 0, step
	case "PageUp":
		return 0, step - height
	case "PageDown":
		return 0, height - step
	case "Home":
		return 0, -all
	case "End":
		return 0, all
	}
	return 0, 0
}
