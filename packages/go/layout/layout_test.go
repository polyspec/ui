package layout

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"regexp"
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
			if at > 0 && at+w > width+1.0/64 { // browsers let a line be one step longer than its room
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

// different names the fixtures that are known to come out in another way than in the browser.
var different = map[string]string{
	"xgrid_aspect_ratio_fill_child_min_width": "Chrome lets a box with a ratio leave its area when only its least height is given",
}

func compare(n *Node, e element, path string) (bad []string) {
	got := [4]float64{n.X, n.Y, n.Width, n.Height}
	for i := range got {
		if math.Abs(got[i]-e.Box[i]) > tolerance || got[i] != got[i] {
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

// The boxes of the browser are rounded to 0.01 px, and the smallest step of a length is 1/64 px.
const tolerance = 0.006

func TestFixtures(t *testing.T) {
	only, show := os.Getenv("ONLY"), os.Getenv("SHOW")
	files, _ := filepath.Glob("../../../tests/cases/layout/*.json")
	if extra := os.Getenv("CASES"); extra != "" {
		files = []string{extra}
	}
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
				if f.Viewport != nil {
					view := &Node{Style: Initial(), Children: []*Node{root}}
					view.Style.Display, view.Style.Position, view.Style.AlignItems, view.Style.RTL = "flex", "absolute", "start", root.Style.RTL
					for a, v := range []string{f.Viewport.Width, f.Viewport.Height} {
						view.Style.Size[a], _ = ParseLength(v)
					}
					Compute(view, maxContent, maxContent)
				} else {
					Compute(root, maxContent, maxContent)
				}
				if out := os.Getenv("BOXES"); out != "" {
					record(t, out, exact(root, name+" "+variant))
				}
				root.X, root.Y = 0, 0
				bad := compare(root, e, "")
				if why := different[name]; why != "" {
					total--
					if len(bad) == 0 {
						t.Errorf("%s is equal now: take it out of the differences", name)
					}
					continue
				}
				if len(bad) == 0 {
					good++
				} else {
					if out := os.Getenv("FAILED"); out != "" {
						record(t, out, name)
					}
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

var named = regexp.MustCompile(`\[|^-?\d{4,}$|repeat\(\d{4,}|^[a-ce-z]\w*( \d+)?$`)

// outside says what no component does: text from top to bottom, floats, the old alignment of HTML, named or thousands of grid lines,
// and a box placed in another one than its parent.
func outside(e element) bool {
	if e.Style["writing-mode"] != "" || e.Style["float"] != "" || strings.HasPrefix(e.Style["text-align"], "-webkit") {
		return true
	}
	for k, v := range e.Style {
		if strings.HasPrefix(k, "grid-") && k != "grid-auto-flow" && v != "auto" && named.MatchString(strings.TrimPrefix(v, "span ")) || strings.Contains(k, "areas") {
			return true
		}
	}
	for _, c := range e.Children {
		if outside(c) || c.Style["position"] == "absolute" && e.Style["position"] == "static" {
			return true
		}
	}
	return false
}

// exact gives all bits of the boxes of a tree, for tests/same.sh.
func exact(n *Node, line string) string {
	for _, v := range []float64{n.X, n.Y, n.Width, n.Height} {
		line += fmt.Sprintf(" %x", math.Float64bits(v+0)) // -0 and 0 are one
	}
	for _, c := range n.Children {
		line = exact(c, line)
	}
	return line
}

// record adds a line to a file: the name of a tree that differs, for tests/oracle/shrink.mjs, or its boxes.
func record(t *testing.T, file, name string) {
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(name + "\n"); err != nil {
		t.Fatal(err)
	}
}
