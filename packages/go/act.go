package a2ui

import "github.com/polyspec/ui/packages/go/layout"

// A Marker is a canvas that is told the box of every piece before the piece is drawn.
type Marker interface{ Piece(box Box, p *Piece) }

// Hit gives the piece at a point and all that hold it, the outermost first. An icon, and words that cannot be chosen, are never it, but what holds
// them. It is the last one that is drawn there, so what a person sees is what
// they press.
func (x *Expander) Hit(p *Piece, n *layout.Node, view *View, px, py float64) ([]*Piece, error) {
	f := &finder{x: px, y: py, open: true}
	if err := x.Paint(p, n, view, f); err != nil || f.found == nil {
		return nil, err
	}
	var path []*Piece
	pathTo(p, f.found, &path)
	return path, nil
}

func pathTo(p, wanted *Piece, path *[]*Piece) bool {
	*path = append(*path, p)
	if p == wanted {
		return true
	}
	for _, c := range p.Children {
		if pathTo(c, wanted, path) {
			return true
		}
	}
	*path = (*path)[:len(*path)-1]
	return false
}

// A finder is a canvas that draws nothing and remembers the last piece at a point.
type finder struct {
	x, y  float64
	open  bool // the point is in all that clips now
	found *Piece
}

// has tells whether a point is in a box and not cut off by its round corners.
func (b Box) has(x, y float64) bool {
	if x < b.X || y < b.Y || x >= b.X+b.W || y >= b.Y+b.H {
		return false
	}
	dx, dy := max(b.X+b.Radius-x, x-(b.X+b.W-b.Radius), 0), max(b.Y+b.Radius-y, y-(b.Y+b.H-b.Radius), 0)
	return b.Radius == 0 || dx*dx+dy*dy <= b.Radius*b.Radius
}

func (f *finder) Piece(box Box, p *Piece) {
	if f.open && box.has(f.x, f.y) && p.Kind != "icon" && (p.Kind != "text" || p.CSS["userSelect"] == "text") {
		f.found = p
	}
}

func (f *finder) Clip(box Box, draw func()) {
	before := f.open
	f.open = before && box.has(f.x, f.y)
	draw()
	f.open = before
}

func (f *finder) Fade(_ float64, draw func())         { draw() }
func (f *finder) Shadow(Box)                          {}
func (f *finder) Fill(Box, Color)                     {}
func (f *finder) Border(Box, [4]float64, Color, bool) {}
func (f *finder) Outline(Box, Color)                  {}
func (f *finder) Text(Box, *Words)                    {}
func (f *finder) Icon(Box, string, Color, bool)       {}
func (f *finder) Image(Box, string)                   {}
func (f *finder) Field(Box, *Piece, *Words)           {}
func (f *finder) View(Box, string)                    {}

// Room gives how far what a piece holds can be scrolled in x and y.
func Room(p *Piece, n *layout.Node) (x, y float64) {
	across, down := scrolls(p)
	if !across && !down {
		return 0, 0
	}
	var right, bottom float64
	var reach func(p *Piece, n *layout.Node, x, y float64)
	reach = func(p *Piece, n *layout.Node, x, y float64) {
		for i, c := range n.Children {
			cx, cy := x+c.X, y+c.Y
			w, h := c.Width, c.Height
			if c.Measure != nil && p.Children[i].CSS["overflow"] == nil { // words that find no room go on under their box
				wide, high, _ := c.Measure(c.Width)
				w, h = max(w, wide), max(h, high)
			}
			if edge, ok := p.Children[i].CSS["borderWidth"].([]any); ok && len(edge) == 4 && p.Children[i].CSS["overflow"] == nil { // a border has its own room where the box has none
				side := func(i int) float64 { v, _ := edge[i].(float64); return v }
				w, h = max(w, side(1)+side(3)), max(h, side(0)+side(2))
			}
			if w > 0 && h > 0 {
				right, bottom = max(right, cx+w), max(bottom, cy+h)
			}
			if o, ok := p.Children[i].CSS["overflow"]; !ok || o == "visible" {
				reach(p.Children[i], c, cx, cy)
			}
		}
	}
	reach(p, n, 0, 0)
	for i, c := range n.Children { // the padding at the end is after the last one of the flow
		if p.Children[i].CSS["position"] != "absolute" {
			right, bottom = max(right, c.X+c.Width+n.Style.Padding[layout.X][1].Value), max(bottom, c.Y+c.Height+n.Style.Padding[layout.Y][1].Value)
		}
	}
	if across {
		x = max(0, right-n.Width)
	}
	if down {
		y = max(0, bottom-n.Height)
	}
	return x, y
}

func scrolls(p *Piece) (x, y bool) {
	switch p.CSS["overflow"] {
	case "auto":
		return true, true
	case "auto hidden":
		return true, false
	case "hidden auto":
		return false, true
	}
	return false, false
}
