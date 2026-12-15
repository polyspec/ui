package a2ui

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/polyspec/ui/packages/go/layout"
)

// squares measures the test font, whose letters are squares. A line breaks at a zero width space, and within a word that is wider than the line.
// squares measures the test font Ahem, whose letters are squares of the size, with the ascent and the capitals at 0.8 of it. Chrome gives the whole half of the leading above the line and the rest below it.
func squares(of *Words, width float64) (float64, float64, float64, float64) {
	size, line, words := of.Size, of.Line, ""
	for _, r := range of.Runs {
		words += r.Text
	}
	if of.Space == "nowrap" {
		width = math.Inf(1)
	}
	lines, at, longest := 0.0, 0.0, 0.0
	for i, word := range strings.Split(words, "​") {
		if i > 0 && width+1.0/64 < size {
			lines++ // the space of no width has its own line where not even a letter fits
		}
		w := size * float64(len([]rune(word)))
		if w == 0 {
			continue
		}
		if lines == 0 || at+w > width+1.0/64 {
			lines, at = lines+1, 0
		}
		if fit := max(1, math.Floor((width+1.0/64)/size)) * size; w > fit {
			more := math.Ceil(w/fit) - 1
			lines, longest, w = lines+more, max(longest, fit), w-more*fit
		}
		at += w
		longest = max(longest, at)
	}
	return longest, lines * line, math.Floor((line-size)/2) + 0.8*size, 0.8 * size
}

// show prints every piece of a tree with its box and the one of Chrome.
func show(p *Piece, n *layout.Node, want [][4]float64, at *int, x, y float64, in string) {
	css, _ := json.Marshal(p.CSS)
	println(in+p.Kind, text(p.Content["text"]), text([]any{x + n.X, y + n.Y, n.Width, n.Height}), text([]any{want[*at][0], want[*at][1], want[*at][2], want[*at][3]}), string(css))
	*at++
	for i := range n.Children {
		show(p.Children[i], n.Children[i], want, at, x+n.X, y+n.Y, in+"  ")
	}
}

// above is true for the piece at a part of the list of all pieces, and for all that hold it.
func above(root *Piece, part float64) func(*Piece) bool {
	var all []*Piece
	holder := map[*Piece]*Piece{}
	var walk func(p *Piece)
	walk = func(p *Piece) {
		all = append(all, p)
		for _, c := range p.Children {
			holder[c] = p
			walk(c)
		}
	}
	walk(root)
	in := map[*Piece]bool{}
	for p := all[int(part*float64(len(all)))]; p != nil; p = holder[p] {
		in[p] = true
	}
	return func(p *Piece) bool { return in[p] }
}

// placed puts the box of a piece in the place of its number.
func placed(mark []any, boxes [][4]float64) any {
	if len(mark) < 2 {
		return mark
	}
	b := boxes[int(mark[1].(float64))]
	if mark[0] == "line" {
		return []any{"fill", []any{b[0], b[1], mark[2], mark[3]}, 0.0, mark[4]}
	}
	if mark[0] == "outline" {
		radius, width := mark[2].(float64), mark[3].(float64)
		room := width + mark[4].(float64)
		if radius > 0 {
			radius += room
		}
		return []any{"border", []any{b[0] - room, b[1] - room, b[2] + 2*room, b[3] + 2*room}, radius, []any{width, width, width, width}, mark[5], false}
	}
	return append([]any{mark[0], []any{b[0], b[1], b[2], b[3]}}, mark[2:]...)
}

func alike(a, b any) bool {
	switch a := a.(type) {
	case float64:
		b, ok := b.(float64)
		return ok && math.Abs(a-b) <= 0.011 // two numbers of two digits
	case []any:
		b, ok := b.([]any)
		if !ok || len(a) != len(b) {
			return false
		}
		for i := range a {
			if !alike(a[i], b[i]) {
				return false
			}
		}
		return true
	}
	return a == b
}

// A recorder writes what is drawn as the marks of the cases.
type recorder struct{ marks []any }

func (r *recorder) add(mark ...any) { r.marks = append(r.marks, mark) }
func at(b Box) any                  { return []any{b.X, b.Y, b.W, b.H} }
func shade(c Color) any {
	return []any{float64(c.R), float64(c.G), float64(c.B), c.A}
}
func runs(w *Words) any {
	out := []any{}
	for _, r := range w.Runs {
		out = append(out, []any{r.Text, r.Weight, r.Mono, shade(r.Color), shade(r.Ground)})
	}
	return out
}
func (r *recorder) Shadow(b Box) {
	r.add("shadow", at(b), b.Radius, fmt.Sprintf("rgba(%d, %d, %d, %.3f) 0px %vpx %vpx 0px", Shadow.Color.R, Shadow.Color.G, Shadow.Color.B, Shadow.Color.A, Shadow.Y, Shadow.Blur))
}
func (r *recorder) Fill(b Box, c Color) { r.add("fill", at(b), b.Radius, shade(c)) }
func (r *recorder) Border(b Box, w [4]float64, c Color, dashed bool) {
	r.add("border", at(b), b.Radius, []any{w[0], w[1], w[2], w[3]}, shade(c), dashed)
}
func (r *recorder) Text(b Box, w *Words) { // Chrome gives the box of the glyphs, the line box without its cut
	b.Y, b.H = b.Y+w.Cut[0], b.H-w.Cut[0]-w.Cut[1]
	r.add("text", at(b), w.Size, w.Line, w.Align, w.Space, w.Ellipsis, w.Struck, w.Selectable, runs(w))
}
func (r *recorder) Icon(b Box, name string, c Color, turning bool) {
	r.add("icon", at(b), shade(c), turning)
}
func (r *recorder) Image(b Box, source string) { r.add("image", at(b), source) }
func (r *recorder) Field(b Box, p *Piece, w *Words) {
	r.add("field", at(b), w.Size, w.Line, w.Align, runs(w))
}
func (r *recorder) View(b Box, source string) { r.add("view", at(b)) }
func (r *recorder) Clip(b Box, draw func()) {
	r.add("clip", at(b), b.Radius)
	draw()
	r.add("end")
}

// The boxes of Chrome are rounded to 0.01 px, and the smallest step of a length is 1/64 px.
// The marks are what Chrome draws, in its order.
func TestPlaceAndPaint(t *testing.T) {
	x, err := NewExpander(contract(t, "contracts/ui/components.json", nil), contract(t, "contracts/ui/tokens.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Element       map[string]any
		Width, Height float64
		Boxes         [][4]float64
		Marks         []any
		Dark          bool
		Hover, Focus  float64
		Points        [][2]float64
		Hits          []*int
		Rooms         [][3]float64
	}
	if extra := os.Getenv("CASES"); extra != "" {
		data, _ := os.ReadFile(extra)
		if err := json.Unmarshal(data, &cases); err != nil {
			t.Fatal(err)
		}
	} else {
		contract(t, "tests/pieces/boxes.json", &cases)
	}
	if len(cases) < 500 {
		t.Fatalf("only %d cases", len(cases))
	}
	themes := map[string]Colors{}
	accent, text := [2]Color{{0, 0xaa, 0x66, 1}, {0x11, 0xff, 0xbb, 1}}, [2]Color{{0x22, 0x11, 0, 1}, {0xff, 0xee, 0xdd, 1}}
	for _, name := range []string{"X", "XXXX", "XX\u200bXXXXX\u200bXXX", "XXXXXXXXXXXXXXXXXXXXXXXX", "a", "b"} {
		themes[name] = Colors{"accent": accent, "text": text}
	}
	total, wrong, unlike, marks := 0, 0, 0, 0
	hits, missed, rooms, narrow := 0, 0, 0, 0
	for i, c := range cases {
		p, err := x.Expand(c.Element)
		if err != nil {
			t.Fatal(err)
		}
		n, err := x.Place(p, squares)
		if err != nil {
			t.Fatal(err)
		}
		view := &layout.Node{Style: layout.Initial(), Children: []*layout.Node{n}}
		view.Style.Display, view.Style.Direction, view.Style.Position = "flex", "column", "relative"
		view.Style.Size = [2]layout.Length{{Unit: layout.Px, Value: c.Width}, {Unit: layout.Px, Value: c.Height}}
		layout.Compute(view, c.Width, c.Height)
		at, bad := 0, false
		var walk func(p *Piece, n *layout.Node, x, y float64)
		walk = func(p *Piece, n *layout.Node, x, y float64) {
			got, want := [4]float64{x + n.X, y + n.Y, n.Width, n.Height}, c.Boxes[at]
			at++
			total++
			for k := range got {
				if !bad && !(math.Abs(got[k]-want[k]) <= 0.006) {
					bad = true
					if wrong++; os.Getenv("SHOW") != "" {
						show(p, n, c.Boxes, new(int), 0, 0, "")
					}
					if wrong < 12 {
						css, _ := json.Marshal(p.CSS)
						t.Errorf("case %d %s in %vx%v, piece %d %s %s\n got %v\nwant %v", i, Canonical(c.Element), c.Width, c.Height, at-1, p.Kind, css, got, want)
					}
				}
			}
			for k := range n.Children {
				walk(p.Children[k], n.Children[k], got[0], got[1])
			}
		}
		walk(p, n, 0, 0)
		if at != len(c.Boxes) {
			t.Fatalf("case %d has %d boxes, and Chrome has %d", i, at, len(c.Boxes))
		}
		got := &recorder{}
		if err := x.Paint(p, n, &View{Dark: c.Dark, Themes: themes, Hovered: above(p, c.Hover), Focused: above(p, c.Focus)}, got); err != nil {
			t.Fatal(err)
		}
		number := map[*Piece]int{}
		var nodes []*layout.Node
		var pieces []*Piece
		var count func(p *Piece, n *layout.Node)
		count = func(p *Piece, n *layout.Node) {
			number[p] = len(nodes)
			nodes, pieces = append(nodes, n), append(pieces, p)
			for k, child := range p.Children {
				count(child, n.Children[k])
			}
		}
		count(p, n)
		for k, point := range c.Points {
			if c.Hits[k] == nil {
				continue
			}
			path, err := x.Hit(p, n, &View{Dark: c.Dark, Themes: themes}, point[0], point[1])
			if err != nil {
				t.Fatal(err)
			}
			hit := -1
			if len(path) > 0 {
				hit = number[path[len(path)-1]]
			}
			if hits++; hit != *c.Hits[k] {
				if missed++; missed < 8 {
					t.Errorf("case %d %s: at %v is piece %d, and Chrome has %d", i, Canonical(c.Element), point, hit, *c.Hits[k])
				}
			}
		}
		for _, room := range c.Rooms {
			at := int(room[0])
			w, h := Room(pieces[at], nodes[at])
			if rooms++; math.Abs(w-room[1]) > 1 || math.Abs(h-room[2]) > 1 { // Chrome gives whole numbers
				if narrow++; narrow < 8 {
					t.Errorf("case %d %s: piece %d scrolls %v %v, and in Chrome %v", i, Canonical(c.Element), at, w, h, room[1:])
				}
			}
		}
		marks += len(c.Marks)
		for k := range max(len(got.marks), len(c.Marks)) {
			var one, want any
			if k < len(got.marks) {
				one = got.marks[k]
			}
			if k < len(c.Marks) {
				want = placed(c.Marks[k].([]any), c.Boxes)
			}
			if !alike(one, want) {
				if unlike++; unlike < 8 {
					t.Errorf("case %d %s, mark %d\n got %s\nwant %s", i, Canonical(c.Element), k, Canonical(one), Canonical(want))
				}
				break
			}
		}
	}
	t.Logf("%d boxes and %d marks in %d cases, %d cases differ in a box and %d in a mark", total, marks, len(cases), wrong, unlike)
	t.Logf("%d points, %d hit another piece; %d pieces that scroll, %d by another length", hits, missed, rooms, narrow)
}
