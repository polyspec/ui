package layout

import (
	"encoding/json"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type fixture struct {
	Viewport *struct{ Width, Height string }
	Variants map[string]element
}

type element struct {
	Tag      string
	Style    map[string]string
	Text     string
	Box      [4]float64
	Children []element
}

// ahem measures the test font: every letter is a square of 10 px, and a line breaks only at a zero width space or a space.
func ahem(text string) func(width float64) (w, h, baseline float64) {
	words := strings.FieldsFunc(text, func(r rune) bool { return r == '​' || r == ' ' || r == '\n' })
	return func(width float64) (float64, float64, float64) {
		lines, at, longest := 1, 0.0, 0.0
		for _, word := range words {
			w := 10 * float64(len([]rune(word)))
			if at > 0 && at+w > width {
				lines, at = lines+1, 0
			}
			at += w
			longest = math.Max(longest, at)
		}
		return longest, 10 * float64(lines), 8
	}
}

func build(t *testing.T, e element, variant string) *Node {
	n := &Node{Style: Initial()}
	n.Style.ContentBox, n.Style.RTL = strings.HasPrefix(variant, "content"), strings.HasSuffix(variant, "rtl")
	for k, v := range e.Style {
		if k == "contain" || k == "float" || k == "clear" || k == "writing-mode" {
			continue
		}
		if err := n.Style.Set(k, v); err != nil {
			t.Fatal(err)
		}
	}
	if e.Text != "" {
		n.Measure = ahem(e.Text)
	}
	for _, c := range e.Children {
		n.Children = append(n.Children, build(t, c, variant))
	}
	return n
}

func compare(n *Node, e element, path string) (bad []string) {
	got := [4]float64{n.X, n.Y, n.Width, n.Height}
	for i := range got {
		if math.Abs(got[i]-e.Box[i]) > 0.1 || got[i] != got[i] {
			bad = append(bad, strings.TrimSpace(strings.Join([]string{path, text(got), "want", text(e.Box)}, " ")))
			break
		}
	}
	for i := range n.Children {
		bad = append(bad, compare(n.Children[i], e.Children[i], path+"/"+string(rune('0'+i%10)))...)
	}
	return bad
}

func text(v any) string {
	if b, ok := v.([4]float64); ok {
		for i := range b {
			if b[i] = math.Round(b[i]*100) / 100; b[i] != b[i] {
				b[i] = -999
			}
		}
		v = b
	}
	out, _ := json.Marshal(v)
	return string(out)
}

func TestFixtures(t *testing.T) {
	only, show := os.Getenv("ONLY"), os.Getenv("SHOW")
	files, _ := filepath.Glob("../../../tests/cases/layout/*.json")
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var all map[string]fixture
		if err := json.Unmarshal(data, &all); err != nil {
			t.Fatal(err)
		}
		group := strings.TrimSuffix(filepath.Base(file), ".json")
		if only != "" && group != only {
			continue
		}
		good, total := 0, 0
		for name, f := range all {
			if outside(f.Variants["border-box ltr"]) {
				continue
			}
			if f.Viewport != nil && f.Variants["border-box ltr"].Style["left"] != "" {
				continue // the root stands where the application puts it
			}
			if strings.HasPrefix(name, "balance_") && group == "flex" {
				continue // flex-wrap: balance is an experiment of one browser
			}
			for variant, e := range f.Variants {
				total++
				root := build(t, e, variant)
				room := pair{maxContent, maxContent}
				if f.Viewport != nil {
					for a, v := range []string{f.Viewport.Width, f.Viewport.Height} {
						if l, _ := ParseLength(v); l.Unit == Px {
							room[a] = l.Value
						} else if l.Unit == MinContent {
							room[a] = minContent
						}
					}
				}
				Compute(root, room[X], room[Y])
				root.X, root.Y = 0, 0
				if bad := compare(root, e, ""); len(bad) == 0 {
					good++
				} else {
					t.Errorf("%s %s (%s): %s", group, name, variant, strings.Join(bad[:min(3, len(bad))], "; "))
					if show != "" && strings.HasPrefix(name, show) {
						out, _ := json.MarshalIndent(e, "", " ")
						t.Log(string(out))
					}
				}
			}
		}
		t.Logf("%s: %d of %d equal", group, good, total)
	}
}

// outside says what no component does: text from top to bottom, floats, the old alignment of HTML, and a box placed in another one than its parent.
func outside(e element) bool {
	if e.Style["writing-mode"] != "" || e.Style["float"] != "" || strings.HasPrefix(e.Style["text-align"], "-webkit") {
		return true
	}
	for _, c := range e.Children {
		if outside(c) || c.Style["position"] == "absolute" && e.Style["position"] == "static" {
			return true
		}
	}
	return false
}
