package a2ui

import (
	"encoding/json"
	"math"
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/polyspec/ui/packages/go/layout"
)

type seen struct {
	Acts   []map[string]any
	Focus  int
	Seen   bool
	Text   *string
	Boxes  [][4]float64
	Scroll [][3]float64
}

// The steps went to Chrome as a mouse, a wheel and a keyboard send them. Every act, what takes the keys, every box and every place of scrolling
// must be the same after every step. CASES names another file.
func TestBehavior(t *testing.T) {
	x, err := NewExpander(contract(t, "contracts/ui/components.json", nil), contract(t, "contracts/ui/tokens.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Element       Element
		Width, Height float64
		First         seen
		Steps         []struct {
			Step []any
			Then seen
		}
	}
	if extra := os.Getenv("CASES"); extra != "" {
		data, _ := os.ReadFile(extra)
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
	} else {
		contract(t, "tests/behavior/cases.json", &cases)
	}
	steps, wrong := 0, 0
	for i, c := range cases {
		screen, acts := c.Element, []any{}
		s := NewSession(x, squares)
		do := func(done []Act) {
			for _, act := range done {
				if act.Set == "" {
					acts = append(acts, map[string]any{"at": act.At, "action": act.Action})
					continue
				}
				acts = append(acts, map[string]any{"at": act.At, "set": act.Set, "to": act.To})
				if act.Held {
					acts[len(acts)-1].(map[string]any)["held"] = true
				}
				find(screen, "", act.At)["props"].(map[string]any)[act.Set] = act.To
				if err := s.Show(screen, c.Width, c.Height); err != nil {
					t.Fatal(err)
				}
			}
		}
		s.Themes = map[string]Colors{}
		for _, name := range []string{"X", "XXXX", "XX\u200bXXXXX\u200bXXX", "XXXXXXXXXXXXXXXXXXXXXXXX", "a", "b"} {
			s.Themes[name] = Colors{}
		}
		if err := s.Show(screen, c.Width, c.Height); err != nil {
			t.Fatal(err)
		}
		differs := func(want seen) string {
			focus, at, scroll := -1, 0, []any{}
			page, node := s.Page()
			now, _ := s.Focus()
			out := ""
			var walk func(p *Piece, n *layout.Node)
			walk = func(p *Piece, n *layout.Node) {
				if p == now {
					focus = at
				}
				if at < len(want.Boxes) {
					b, w := s.Box(p), want.Boxes[at]
					if out == "" && (math.Abs(b.X-w[0]) > 0.02 || math.Abs(b.Y-w[1]) > 0.02 || math.Abs(b.W-w[2]) > 0.02 || math.Abs(b.H-w[3]) > 0.02) {
						out = "box " + strconv.Itoa(at) + " " + p.Kind + " is " + text([]any{b.X, b.Y, b.W, b.H}) + ", and " + text([]any{w[0], w[1], w[2], w[3]}) + " in Chrome"
					}
				}
				if got := s.scroll[s.names[p]]; got != [2]float64{} {
					scroll = append(scroll, []any{float64(at), got[0], got[1]})
				}
				at++
				for k, c := range p.Children {
					walk(c, n.Children[k])
				}
			}
			walk(page, node)
			list, places := []any{}, []any{}
			for _, a := range want.Acts {
				list = append(list, a)
			}
			for _, p := range want.Scroll {
				places = append(places, []any{p[0], p[1], p[2]})
			}
			got := text([]any{list2(acts), float64(focus), s.seen, float64(at)})
			if w := text([]any{list2(list), float64(want.Focus), want.Seen, float64(len(want.Boxes))}); got != w {
				return "acts, focus and pieces are " + got + ", and " + w + " in Chrome"
			}
			if text(scroll) != text(places) {
				return "it is scrolled " + text(scroll) + ", and " + text(places) + " in Chrome"
			}
			return out
		}
		bad, told := differs(c.First), []string{}
		for k := 0; k < len(c.Steps) && bad == ""; k++ {
			step, then := c.Steps[k].Step, c.Steps[k].Then
			acts = []any{}
			steps++
			told = append(told, text(step))
			point := func(i int) (x, y float64) { p := step[i].([]any); return p[0].(float64), p[1].(float64) }
			switch step[0] {
			case "press":
				do(s.Down(point(1)))
				do(s.Up(point(1)))
			case "drag":
				do(s.Down(point(1)))
				do(s.Move(point(2)))
				do(s.Up(point(2)))
			case "cancel":
				do(s.Down(point(1)))
				do(s.Move(point(2)))
				do(s.Cancel())
			case "wheel":
				x, y := point(1)
				s.Wheel(x, y, step[2].(float64), step[3].(float64))
			case "key":
				done, known := s.Key(step[1].(string), step[2] == true)
				if do(done); !known {
					do(typeIn(s, then.Text))
				}
			case "show":
				screen = step[1].(map[string]any)
				if err := s.Show(screen, c.Width, c.Height); err != nil {
					t.Fatal(err)
				}
			case "text":
				words, _ := step[1].(string)
				do(typeIn(s, &words))
			}
			bad = differs(then)
		}
		if bad != "" {
			if wrong++; wrong < 8 {
				if len(told) > 4 {
					told = told[len(told)-4:]
				}
				t.Errorf("case %d %.300s\n after %s:\n %.900s", i, Canonical(c.Element), strings.Join(told, " "), bad)
			}
		}
	}
	t.Logf("%d screens and %d steps, %d differ", len(cases), steps, wrong)
}

func list2(v []any) any { return v }

// typeIn does what the place of writing of a host does: it tells the words when they change.
func typeIn(s *Session, words *string) []Act {
	if p, now := s.Focus(); words != nil && p != nil && p.Kind == "field" && *words != now {
		return s.Write(*words)
	}
	return nil
}

// A part gives a Tab back at its two ends, takes no key before it has been entered, and keeps the keys of a layer.
func TestPart(t *testing.T) {
	x, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(x, squares)
	s.Part = true
	button := func(label string) any {
		return map[string]any{"component": "Button", "id": label, "props": map[string]any{"label": label, "action": "a"}}
	}
	screen := func(more ...any) Element {
		return Element{"component": "Row", "props": map[string]any{"children": append([]any{button("a"), button("b")}, more...)}}
	}
	step := func(key string, shift, known bool, focus string) {
		t.Helper()
		if _, got := s.Key(key, shift); got != known || s.focus != "" != (focus != "") || focus != "" && s.pieces[s.focus].At != focus {
			t.Fatalf("%s: known %v, the keys are at %q, not %q", key, got, s.focus, focus)
		}
	}
	if err := s.Show(screen(), 300, 300); err != nil {
		t.Fatal(err)
	}
	step("Tab", false, false, "")
	if !s.Enter(false) {
		t.Fatal("no stop")
	}
	step("Tab", false, true, "b")
	step("Tab", false, false, "")
	s.Enter(true)
	step("Tab", true, true, "a")
	step("Tab", true, false, "")
	layer := map[string]any{"component": "Dialog", "props": map[string]any{"title": "x", "child": button("c")}}
	if err := s.Show(screen(layer), 300, 300); err != nil {
		t.Fatal(err)
	}
	step("Tab", false, true, "c")

	// Its layers stand in the window, which is 100 points more on the left and over it.
	s = NewSession(x, squares)
	s.Part, s.Window = true, Box{X: -100, Y: -100, W: 600, H: 500}
	choose := Element{"component": "Select", "id": "s", "props": map[string]any{"value": "a", "options": []any{map[string]any{"value": "a", "label": "a"}, map[string]any{"value": "b", "label": "b"}}}}
	if err := s.Show(choose, 300, 28); err != nil {
		t.Fatal(err)
	}
	s.Enter(false)
	step("ArrowDown", false, true, "s")
	if err := s.Show(choose, 300, 28); err != nil {
		t.Fatal(err)
	}
	if !s.Layered() {
		t.Fatal("no options")
	}
	list := s.Box(s.page.Children[1])
	if under := s.Box(s.page.Children[0]).H; list.X != 0 || list.Y <= under {
		t.Fatalf("the options stand at %v, not under %v", list, under)
	}
	s.Down(200, -80)
	if err := s.Show(choose, 300, 28); err != nil {
		t.Fatal(err)
	}
	if s.Layered() {
		t.Fatal("a press beside the options does not leave them")
	}
}

// A field of a number has words, also before a person writes in it.
func TestTheWordsOfANumber(t *testing.T) {
	x, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(x, squares)
	if err := s.Show(Element{"component": "Stepper", "id": "n", "props": map[string]any{"value": 12.0}}, 300, 28); err != nil {
		t.Fatal(err)
	}
	var found []string
	var walk func(p *Piece)
	walk = func(p *Piece) {
		if p.Kind == "field" {
			found = append(found, p.Text())
		}
		for _, child := range p.Children {
			walk(child)
		}
	}
	walk(s.page)
	if len(found) != 1 || found[0] != "12" {
		t.Fatalf("the words are %q", found)
	}
}

// The list that an element of a row opens is a part of that element.
func TestTheOptionsOfARow(t *testing.T) {
	x, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(x, squares)
	choose := Element{"component": "Select", "id": "kind@/rows/0", "props": map[string]any{"value": "a", "options": []any{map[string]any{"value": "a", "label": "a"}}}}
	if err := s.Show(choose, 300, 300); err != nil {
		t.Fatal(err)
	}
	s.Enter(false)
	s.Key("ArrowDown", false)
	if err := s.Show(choose, 300, 300); err != nil {
		t.Fatal(err)
	}
	if page, _ := s.Page(); len(page.Children) < 2 || page.Children[1].At != "kind/options@/rows/0" {
		t.Fatalf("the list is not the one of the row: %v", page.Children)
	}
}

// Other tokens leave the open list and what has the keys.
func TestTheKeysStayInAnotherStyle(t *testing.T) {
	x, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	other, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(x, squares)
	choose := Element{"component": "Select", "id": "kind", "props": map[string]any{"value": "a", "options": []any{map[string]any{"value": "a", "label": "a"}}}}
	show := func() {
		if err := s.Show(choose, 300, 300); err != nil {
			t.Fatal(err)
		}
	}
	show()
	s.Enter(false)
	s.Key("ArrowDown", false)
	show()
	s.Restyle(other)
	show()
	if p, _ := s.Focus(); !s.Layered() || p == nil || p.Content["role"] != "option" {
		t.Fatalf("the list is open: %v, and %v has the keys", s.Layered(), p)
	}
}

// A step of assistive technology changes a slider within its ends and gives it no keys.
func TestAStepChangesASlider(t *testing.T) {
	x, err := NewExpander(ComponentsContract, TokensContract)
	if err != nil {
		t.Fatal(err)
	}
	s := NewSession(x, squares)
	if err := s.Show(Element{"component": "Slider", "id": "gap", "props": map[string]any{"value": 9.0, "max": 10.0, "step": 2.0}}, 300, 300); err != nil {
		t.Fatal(err)
	}
	var slider *Piece
	for p := range s.names {
		if p.At == "gap" && p.Content["drag"] != nil {
			slider = p
		}
	}
	if value, least, most, ok := slider.Range(); value != 9 || least != 0 || most != 10 || !ok {
		t.Fatalf("the range is %v from %v to %v", value, least, most)
	}
	for _, c := range []struct {
		up bool
		to float64
	}{{true, 10}, {false, 7}} {
		if acts := s.Step(slider, c.up); len(acts) != 1 || acts[0].To != c.to || acts[0].Held {
			t.Fatalf("a step up %v gives %v, want %v", c.up, acts, c.to)
		}
	}
	if p, _ := s.Focus(); p != nil {
		t.Fatalf("%s has the keys", p.At)
	}
}
