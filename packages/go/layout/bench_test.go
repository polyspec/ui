package layout

import "testing"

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
