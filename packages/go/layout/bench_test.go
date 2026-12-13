package layout

import (
	"slices"
	"testing"
)

// rows is a list as applications have it: a column of rows with an icon, a text that takes the room, and a button.
func rows(n int) *Node {
	node := func(children []*Node, set ...string) *Node {
		b := &Node{Style: Initial(), Children: children}
		for i := 0; i < len(set); i += 2 {
			if err := b.Style.Set(set[i], set[i+1]); err != nil {
				panic(err)
			}
		}
		return b
	}
	list := node(nil, "display", "flex", "flex-direction", "column", "width", "320px", "row-gap", "4px")
	for range n {
		label := node(nil)
		label.Measure = func(width float64) (w, h, baseline float64) { return 120, 16, 12 }
		list.Children = append(list.Children, node([]*Node{
			node(nil, "width", "16px", "height", "16px"),
			node([]*Node{label}, "flex-grow", "1", "min-width", "0"),
			node(nil, "width", "24px", "height", "24px"),
		}, "display", "flex", "align-items", "center", "column-gap", "8px", "padding-left", "12px", "padding-right", "12px"))
	}
	return list
}

func BenchmarkRows1000(b *testing.B) {
	list := rows(1000)
	for b.Loop() {
		Compute(list, 320, 800)
	}
}

// nest puts boxes of all kinds into each other.
func nest(depth int) *Node {
	n := &Node{Style: Initial()}
	n.Measure = func(width float64) (w, h, baseline float64) {
		if width < 80 {
			return 40, 32, 12
		}
		return 80, 16, 12
	}
	kinds := [][]string{
		{"display", "flex"},
		{"display", "flex", "flex-direction", "column", "align-items", "center"},
		{"display", "grid", "grid-template-columns", "1fr auto"},
		{},
	}
	for d := range depth {
		p := &Node{Style: Initial(), Children: []*Node{n}}
		set := kinds[d%len(kinds)]
		for i := 0; i < len(set); i += 2 {
			if err := p.Style.Set(set[i], set[i+1]); err != nil {
				panic(err)
			}
		}
		n = p
	}
	return n
}

func (n *Node) boxes() (out [][4]float64) {
	out = append(out, [4]float64{n.X, n.Y, n.Width, n.Height})
	for _, c := range n.Children {
		out = append(out, c.boxes()...)
	}
	return out
}

// The same tree gives the same boxes again, also after it had another size in between.
func TestSameAgain(t *testing.T) {
	for name, tree := range map[string]*Node{"rows": rows(50), "nest": nest(16)} {
		Compute(tree, 320, 800)
		first := tree.boxes()
		Compute(tree, 320, 800)
		if !slices.Equal(first, tree.boxes()) {
			t.Errorf("%s: the second time gives other boxes", name)
		}
		Compute(tree, 150, 90)
		Compute(tree, 320, 800)
		if !slices.Equal(first, tree.boxes()) {
			t.Errorf("%s: another size in between gives other boxes", name)
		}
	}
}

// A box must not ask its children more often the deeper it stands.
func TestDepth(t *testing.T) {
	most := func(depth int) (most int) {
		n := nest(depth)
		Compute(n, 320, 800)
		for ; len(n.Children) > 0; n = n.Children[0] {
			most = max(most, len(n.known))
		}
		return most
	}
	shallow, deep := most(16), most(64)
	t.Logf("inputs of one box: %d at a depth of 16, %d at 64", shallow, deep)
	if deep > 2*shallow {
		t.Errorf("a box gets %d inputs at a depth of 64, and %d at 16", deep, shallow)
	}
}

// BenchmarkDense10000 places the longest list that A2UI shows in a grid that looks for free places from the beginning.
func BenchmarkDense10000(b *testing.B) {
	root := &Node{Style: Initial()}
	for name, value := range map[string]string{"display": "grid", "grid-auto-flow": "row dense", "grid-template-columns": "repeat(3, 1fr)"} {
		if err := root.Style.Set(name, value); err != nil {
			b.Fatal(err)
		}
	}
	for range 10000 {
		root.Children = append(root.Children, &Node{Style: Initial()})
	}
	for b.Loop() {
		Compute(root, 600, maxContent)
	}
}
