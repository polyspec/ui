package a2ui

import (
	"encoding/json"
	"math"
	"os"
	"strings"
	"testing"

	"github.com/polyspec/ui/packages/go/layout"
)

// squares measures the test font, whose letters are squares. A line breaks at a zero width space, and within a word that is wider than the line.
func squares(sizes map[string][2]float64) Measure {
	return func(p *Piece, width float64) (float64, float64, float64) {
		if p.Kind != "text" {
			return 0, 0, 0
		}
		step, _ := p.CSS["textStyle"].(string)
		size, line := sizes[step][0], sizes[step][1]
		words, _ := p.Content["text"].(string)
		if v := p.Content["text"]; v != nil && words == "" {
			words = text(v)
		}
		runs, _ := p.Content["runs"].([]any)
		for _, r := range runs {
			words += text(r.(map[string]any)["text"])
		}
		if p.CSS["whiteSpace"] == "nowrap" {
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
		return longest, lines * line, line
	}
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

// The boxes of Chrome are rounded to 0.01 px, and the smallest step of a length is 1/64 px.
func TestPlace(t *testing.T) {
	x, err := NewExpander(contract(t, "contracts/ui/components.json", nil), contract(t, "contracts/ui/tokens.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	var tokens struct{ Text map[string][2]float64 }
	contract(t, "contracts/ui/tokens.json", &tokens)
	var cases []struct {
		Element       map[string]any
		Width, Height float64
		Boxes         [][4]float64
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
	total, wrong := 0, 0
	for i, c := range cases {
		p, err := x.Expand(c.Element)
		if err != nil {
			t.Fatal(err)
		}
		n, err := x.Place(p, squares(tokens.Text))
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
	}
	t.Logf("%d boxes in %d cases, %d cases differ", total, len(cases), wrong)
}
