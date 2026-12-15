package a2ui

import (
	"math"
	"slices"
	"strconv"
	"strings"

	"github.com/polyspec/ui/packages/go/layout"
)

// A Session is a screen that a person uses: it lays out and draws what the application shows, and what takes an event tells what it did. The host gives it
// the pointer, the wheel, the keys and the words that its own place of writing holds.
type Session struct {
	Dark   bool
	Themes map[string]Colors // of the application
	Part   bool              // it stands in a page that the application draws, which has the keys beside it
	// Window is where the window is around a part, in the points of the part: the page of its layers.
	Window Box

	x       *Expander
	measure Measure
	acts    []Act

	screen        Element
	width, height float64
	page          *Piece
	node          *layout.Node
	names         map[*Piece]string // a name that a piece keeps from one screen to the next
	pieces        map[string]*Piece
	nodes         map[*Piece]*layout.Node
	over          map[*Piece]*Piece // what holds a piece

	focus  string
	lost   []string // while nothing takes the keys that the screen keeps: the stops before the place where they were, never nil then
	seen   bool     // what takes the keys is shown: a key brought them there, or it is a field
	opened string
	open   []layer // the layers now, and what took the keys before each
	draft  *string // the words of a field that is being written in
	scroll map[string][2]float64
	hover  []string
	down   []string
	away   bool // the press began beside the layer on top, so it only leaves that layer
	drag   *struct {
		name  string
		from  [2]float64
		value float64
	}
}

type layer struct{ at, back string }

// NewSession makes a session without a screen.
func NewSession(x *Expander, measure Measure) *Session {
	return &Session{x: x, measure: measure, scroll: map[string][2]float64{}}
}

// Restyle gives the session the components in other tokens, such as the colors of another theme. The next Show draws with them, and what
// takes the keys, the words that are being written, the open layers and the places of scrolling stay.
func (s *Session) Restyle(x *Expander) { s.x = x }

// done gives what was done since the last time. The application does it and shows the screen again.
func (s *Session) done() []Act {
	acts := s.acts
	s.acts = nil
	return acts
}

// Show lays a screen out in a room. What takes the keys, the words that are being written and the places of scrolling stay.
func (s *Session) Show(screen Element, width, height float64) error {
	main, err := s.x.Expand(screen)
	if err != nil {
		return err
	}
	page := lift(main)
	past := s.before()
	s.screen, s.width, s.height = screen, width, height
	if s.opened != "" {
		var opener *Piece
		each(page, func(p *Piece) {
			if opener == nil && p.At == s.opened && valueOf(p, "press")["open"] != nil {
				opener = p
			}
		})
		element := find(screen, "", s.opened)
		if opener == nil || element == nil {
			s.opened = ""
		} else {
			wide := 0.0
			for p, n := range s.nodes {
				if p.At == s.opened && p.Content["role"] == "combobox" {
					wide = n.Width
				}
			}
			list, err := s.x.options(opener, element, wide)
			if err != nil {
				return err
			}
			page.Children = append(page.Children, list)
		}
	}
	node, err := s.x.Place(page, s.measure)
	if err != nil {
		return err
	}
	around := s.around()
	for i, p := range page.Children {
		if i == 0 {
			continue
		}
		css := map[string]float64{"left": 0, "top": 0}
		if p.CSS["anchor"] == "page" {
			css = map[string]float64{"left": around.X, "top": around.Y, "width": around.W, "height": around.H}
		}
		for word, v := range css {
			node.Children[i].Style.Set(word, strconv.FormatFloat(v, 'f', -1, 64)+"px")
		}
	}
	layout.Compute(node, width, height)
	s.page, s.node = page, node
	if err := s.x.Paint(page, node, s.view(), &finder{}); err != nil {
		return err
	}
	s.names, s.pieces, s.nodes, s.over = map[*Piece]string{}, map[string]*Piece{}, map[*Piece]*layout.Node{}, map[*Piece]*Piece{}
	count := map[string]int{}
	var walk func(p *Piece, n *layout.Node)
	walk = func(p *Piece, n *layout.Node) {
		name := p.Kind + " " + p.At
		count[name]++
		name += " " + strconv.Itoa(count[name])
		s.names[p], s.pieces[name], s.nodes[p] = name, p, n
		for i, c := range p.Children {
			s.over[c] = p
			walk(c, n.Children[i])
		}
	}
	walk(page, node)
	for name := range s.scroll {
		s.move(name, 0, 0)
	}
	s.place()

	before, seen := s.focus, s.seen
	if s.focus != "" && (s.pieces[s.focus] == nil || !takes(s.pieces[s.focus])) {
		s.focus, s.draft, s.seen, s.lost = "", nil, false, past
	}
	now, gone := layers(page)[1:], ""
	s.open = slices.DeleteFunc(s.open, func(o layer) bool {
		left := !slices.ContainsFunc(now, func(p *Piece) bool { return p.At == o.at })
		if left && gone == "" {
			gone = o.back
		}
		return left
	})
	for _, p := range now {
		if !slices.ContainsFunc(s.open, func(o layer) bool { return o.at == p.At }) {
			s.open = append(s.open, layer{p.At, before})
			s.take(first(p), seen)
		}
	}
	if s.focus == "" && gone != "" {
		s.take(s.pieces[gone], seen)
	}
	return nil
}

// before are the stops before what has the keys.
func (s *Session) before() []string {
	past := []string{}
	if s.focus == "" {
		return past
	}
	all, focus := layers(s.page), s.pieces[s.focus]
	for _, p := range stops(all[len(all)-1], focus) {
		if p == focus {
			return past
		}
		past = append(past, s.names[p])
	}
	return []string{}
}

// onward is where a Tab goes when what had the keys is gone: on from the stop before it, or nil beyond the last or the first one.
func (s *Session) onward(shift bool) *Piece {
	all := layers(s.page)
	top := all[len(all)-1]
	var from *Piece
	for _, name := range s.lost {
		if p := s.pieces[name]; p != nil && takes(p) && holdsPiece(top, p) {
			from = p
		}
	}
	if shift {
		return from
	}
	list := stops(top, from)
	if i := slices.Index(list, from) + 1; i < len(list) {
		return list[i]
	}
	return nil
}

// Holds tells whether the screen has the keys, also while nothing in it takes them.
func (s *Session) Holds() bool { return s.focus != "" || s.lost != nil }

func each(p *Piece, do func(*Piece)) {
	do(p)
	for _, c := range p.Children {
		each(c, do)
	}
}

func whole(v float64) float64 { return math.Floor(v + 0.5) }

// move scrolls a piece to a whole point, as far as what it holds goes.
func (s *Session) move(name string, dx, dy float64) bool {
	p := s.pieces[name]
	if p == nil {
		delete(s.scroll, name)
		return false
	}
	was := s.scroll[name]
	w, h := Room(p, s.nodes[p])
	now := [2]float64{whole(max(0, min(w, was[0]+dx))), whole(max(0, min(h, was[1]+dy)))}
	s.scroll[name] = now
	return now != was
}

// around is the page of the layers: the window around a part, else the page of the screen.
func (s *Session) around() Box {
	if s.Part {
		return s.Window
	}
	return Box{W: s.width, H: s.height}
}

// place puts every layer that has an anchor beside it.
func (s *Session) place() {
	for i, p := range s.page.Children[1:] {
		if name, _ := p.CSS["anchor"].(string); name != "page" {
			var anchor Box
			found := false
			each(s.page, func(a *Piece) {
				if !found && a.At == name {
					anchor, found = s.Box(a), true
				}
			})
			n := s.node.Children[i+1]
			n.X, n.Y = beside(anchor, n.Width, n.Height, s.around(), s.x.room.Layer.Gap, s.x.room.Layer.Edge)
		}
	}
}

// Box is where a piece of the page is now.
func (s *Session) Box(p *Piece) Box {
	n := s.nodes[p]
	b := Box{X: n.X, Y: n.Y, W: n.Width, H: n.Height}
	for p = s.over[p]; p != nil; p = s.over[p] {
		at := s.scroll[s.names[p]]
		b.X, b.Y = b.X+s.nodes[p].X-at[0], b.Y+s.nodes[p].Y-at[1]
	}
	return b
}

// Page is what the session shows: the screen, and after it what stands over it.
func (s *Session) Page() (*Piece, *layout.Node) { return s.page, s.node }

// Focus is the piece that takes the keys, or nil. A host puts its place of writing into the box of a field that has them, with the words of the field.
func (s *Session) Focus() (p *Piece, words string) {
	p = s.pieces[s.focus]
	if p != nil && p.Kind == "field" {
		words = p.Text()
		if s.draft != nil {
			words = *s.draft
		}
	}
	return p, words
}

// Paint draws the page as it is now, without the layers of a part.
func (s *Session) Paint(canvas Canvas) error {
	if s.Part {
		return s.x.Paint(s.page.Children[0], s.node.Children[0], s.view(), canvas)
	}
	return s.x.Paint(s.page, s.node, s.view(), canvas)
}

// Layered tells whether something stands over the screen.
func (s *Session) Layered() bool { return s.page != nil && len(s.page.Children) > 1 }

// PaintLayers draws the layers of a part, which the application lets stand over everything in its window.
func (s *Session) PaintLayers(canvas Canvas) error {
	for i, p := range s.page.Children[1:] {
		if err := s.x.Paint(p, s.node.Children[i+1], s.view(), canvas); err != nil {
			return err
		}
	}
	return nil
}

func (s *Session) view() *View {
	in := map[*Piece]bool{}
	if s.seen {
		for p := s.pieces[s.focus]; p != nil; p = s.over[p] {
			in[p] = true
		}
	}
	return &View{
		Dark: s.Dark, Themes: s.Themes,
		Hovered: func(p *Piece) bool { return slices.Contains(s.hover, s.names[p]) },
		Focused: func(p *Piece) bool { return in[p] },
		Scroll:  func(p *Piece) (x, y float64) { at := s.scroll[s.names[p]]; return at[0], at[1] },
	}
}

// hit gives the pieces at a point, the innermost first.
func (s *Session) hit(x, y float64) []*Piece {
	if s.page == nil {
		return nil
	}
	path, _ := s.x.Hit(s.page, s.node, s.view(), x, y) // Show found every fault of the page
	slices.Reverse(path)
	return path
}

func (s *Session) called(path []*Piece) []string {
	out := make([]string, len(path))
	for i, p := range path {
		out[i] = s.names[p]
	}
	return out
}

// beside tells whether the pieces at a point are beside the layer on top.
func (s *Session) beside(path []*Piece) bool {
	all := layers(s.page)
	return len(all) > 1 && !slices.Contains(path, all[len(all)-1])
}

// take gives the keys to a piece, and scrolls until it is seen.
func (s *Session) take(p *Piece, seen bool) {
	if p == nil {
		return
	}
	name := s.names[p]
	s.give(name, seen)
	s.reveal(p)
}

// reveal scrolls until a piece is seen.
func (s *Session) reveal(p *Piece) {
	for holder := s.over[p]; holder != nil; holder = s.over[holder] {
		if across, down := scrolls(holder); across || down {
			a, b := s.Box(p), s.Box(holder)
			s.move(s.names[holder], reveal(a.X, a.W, b.X, b.W), reveal(a.Y, a.H, b.Y, b.H))
		}
	}
	s.place()
}

// give moves the keys. A field of a number writes when they leave it, and shows its value again when its words are none.
func (s *Session) give(name string, seen bool) {
	if name != s.focus {
		s.commit()
	}
	s.focus, s.lost = name, nil
	s.seen = name != "" && (seen || s.pieces[name] != nil && s.pieces[name].Kind == "field")
}

func (s *Session) commit() {
	p, draft := s.pieces[s.focus], s.draft
	s.draft = nil
	if p == nil || draft == nil {
		return
	}
	if act := written(p, *draft); valueOf(p, "number") != nil && act != nil {
		s.acts = append(s.acts, *act)
	}
	if act := actionOf(p, "done"); act != nil {
		s.acts = append(s.acts, *act)
	}
}

// Down is a press of the pointer, Move its way and Up its end. A press counts where it ends on the piece on which it began. One beside the
// layer on top leaves that layer.
func (s *Session) Down(x, y float64) []Act {
	s.begin(x, y)
	return s.done()
}

func (s *Session) begin(x, y float64) {
	path := s.hit(x, y)
	s.down = s.called(path)
	if s.away = s.beside(path); s.away {
		all := layers(s.page)
		s.leave(actionOf(all[len(all)-1], "escape"))
		return
	}
	if i := slices.IndexFunc(path, func(p *Piece) bool { return takes(p) || p.Content["disabled"] == true }); i >= 0 && path[i].Content["drag"] != nil {
		s.drag = &struct {
			name  string
			from  [2]float64
			value float64
		}{s.names[path[i]], [2]float64{x, y}, numberOr(valueOf(path[i], "drag")["value"], 0)}
		s.pull(x, y, true)
	}
	i := slices.IndexFunc(s.down, func(name string) bool { p := s.pieces[name]; return p != nil && takes(p) })
	if i < 0 {
		s.give("", false)
		return
	}
	s.give(s.down[i], s.seen && s.focus == s.down[i])
}

// pull gives the value of the drag at a point: held while it goes on, and unless it is the one at the start when it ends.
func (s *Session) pull(x, y float64, held bool) {
	p := s.pieces[s.drag.name]
	if p == nil || valueOf(p, "drag") == nil {
		return
	}
	box, knob := s.Box(p), 0.0
	if n := s.nodes[p]; len(n.Children) > 1 {
		knob = n.Children[1].Width
	}
	before := any(s.drag.value)
	if held {
		before = valueOf(p, "drag")["value"]
	}
	if to, ok := dragged(p, box.X, box.W, knob, s.drag.from, [2]float64{x, y}, s.drag.value); ok {
		if act := dragTo(p, to, before, held); act != nil {
			s.acts = append(s.acts, *act)
		}
	}
}

func (s *Session) Move(x, y float64) []Act {
	if s.drag != nil {
		s.pull(x, y, true)
	}
	s.hover = s.called(s.hit(x, y))
	return s.done()
}

func (s *Session) Up(x, y float64) []Act {
	s.end(x, y)
	return s.done()
}

// Cancel ends a press that the system takes away: a drag gives the value at its start back, and nothing is pressed.
func (s *Session) Cancel() []Act {
	if s.drag != nil {
		if p := s.pieces[s.drag.name]; p != nil && valueOf(p, "drag") != nil {
			if act := dragTo(p, s.drag.value, valueOf(p, "drag")["value"], true); act != nil {
				s.acts = append(s.acts, *act)
			}
		}
	}
	s.drag, s.down = nil, nil
	return s.done()
}

func (s *Session) end(x, y float64) {
	if s.drag != nil {
		s.pull(x, y, false)
		s.drag = nil
		return
	}
	if s.away {
		return
	}
	path := s.hit(x, y)
	for _, p := range path {
		if slices.Contains(s.down, s.names[p]) && (takes(p) || p.Content["disabled"] == true) {
			s.run(pressed(p))
			return
		}
	}
}

// Press presses a piece of the page for a program, which has no pointer.
func (s *Session) Press(p *Piece) []Act {
	if p.Kind == "field" && takes(p) {
		s.take(p, true)
	} else if takes(p) {
		s.run(pressed(p))
	}
	return s.done()
}

// Step changes the value of a piece that a drag changes, as an arrow does, for a program or assistive technology: up, or down.
func (s *Session) Step(p *Piece, up bool) []Act {
	if d := valueOf(p, "drag"); d != nil {
		by := numberOr(d["step"], 1)
		if d["axis"] != nil {
			by = s.x.room.Move.Arrow
		}
		if !up {
			by = -by
		}
		s.run(keyed{act: dragTo(p, bounded(d, numberOr(d["value"], 0)+by), d["value"], false)})
	}
	return s.done()
}

// Range is the value of a piece that a drag changes, with its least and its greatest one, and false for another piece.
// A piece that has no greatest one, such as a splitter, gives its value for it.
func (p *Piece) Range() (value, least, most float64, ok bool) {
	d := valueOf(p, "drag")
	if d == nil {
		return 0, 0, 0, false
	}
	value = numberOr(d["value"], 0)
	if d["axis"] != nil {
		return value, 0, value, true
	}
	return value, numberOr(d["min"], 0), numberOr(d["max"], 100), true
}

func (s *Session) close() {
	s.opened = ""
	s.Show(s.screen, s.width, s.height)
}

func (s *Session) leave(act *Act) {
	if s.opened != "" {
		s.close()
	} else if act != nil {
		s.acts = append(s.acts, *act)
	}
}

func (s *Session) run(did keyed) {
	if did.focus != nil {
		s.take(did.focus, true)
	}
	switch {
	case did.leave:
		s.leave(did.act)
	case did.open != nil:
		s.opened = did.open.At
		s.Show(s.screen, s.width, s.height)
	case did.act != nil:
		if s.opened != "" {
			s.close()
		}
		s.acts = append(s.acts, *did.act)
	}
}

// Wheel scrolls the innermost piece at the pointer that can go on in that direction.
func (s *Session) Wheel(x, y, dx, dy float64) {
	for _, by := range [][2]float64{{dx, 0}, {0, dy}} {
		for _, p := range s.hit(x, y) {
			if across, down := scrolls(p); (by[0] != 0 && across || by[1] != 0 && down) && s.move(s.names[p], by[0], by[1]) {
				break
			}
		}
	}
	s.place()
}

// Key is a key by its name on the web: Tab, Enter, Escape, ArrowDown, Home or " ". It tells whether the key was one of the kit. Another one
// belongs to the place of writing, to a view or to the application.
func (s *Session) Key(key string, shift bool) ([]Act, bool) {
	if key == "Tab" && s.lost != nil {
		if p := s.onward(shift); p != nil {
			s.take(p, true)
			return s.done(), true
		}
	}
	if s.Part && s.page != nil && (s.focus == "" && (s.lost == nil || key == "Tab") && len(layers(s.page)) == 1 || leaves(s.page, s.pieces[s.focus], key, shift)) {
		return s.Blur(), false
	}
	known := s.key(key, shift)
	return s.done(), known
}

// Enter gives the keys to the first stop of a part, or to the last one when they come from behind it. It says whether there is one.
func (s *Session) Enter(back bool) bool {
	if s.page == nil {
		return false
	}
	did, _ := keyOf(s.page, nil, "Tab", back, 0)
	s.run(did)
	return did.focus != nil
}

// Blur takes the keys away. A field of a number writes its words.
func (s *Session) Blur() []Act {
	s.give("", false)
	return s.done()
}

func (s *Session) key(key string, shift bool) bool {
	if s.page == nil {
		return false
	}
	if p := s.pieces[s.focus]; key == "Enter" && p != nil && p.Kind == "field" {
		s.commit()
	}
	did, known := keyOf(s.page, s.pieces[s.focus], key, shift, s.x.room.Move.Arrow)
	if s.focus != "" {
		s.seen = true
	}
	if known {
		s.run(did)
		return true
	}
	if p := s.pieces[s.focus]; p != nil && p.Kind == "field" && !strings.HasPrefix(key, "Page") {
		if strings.HasPrefix(key, "Arrow") || key == "Home" || key == "End" { // a key that moves the caret shows it, as Chrome shows a caret
			for holder := s.over[p]; holder != nil; holder = s.over[holder] {
				if across, down := scrolls(holder); across || down {
					a, b := s.Box(p), s.Box(holder)
					s.move(s.names[holder], middle(a.X, a.W, b.X, b.W), middle(a.Y, a.H, b.Y, b.H))
				}
			}
			s.place()
		}
		return false
	}
	return s.wander(key)
}

// wander scrolls by a key what holds the piece with the keys, or else the last place of a press.
func (s *Session) wander(key string) bool {
	here := s.down
	if p := s.pieces[s.focus]; p != nil {
		here = nil
		for ; p != nil; p = s.over[p] {
			here = append(here, s.names[p])
		}
	}
	for _, name := range here {
		p := s.pieces[name]
		if p == nil {
			continue
		}
		across, down := scrolls(p)
		x, y := steps(key, s.nodes[p].Height, s.x.room.Move.Scroll)
		if (x != 0 && across || y != 0 && down) && s.move(name, x, y) {
			s.place()
			return true
		}
	}
	return false
}

// Write gives the words of the field that has the keys, at every change.
func (s *Session) Write(words string) []Act {
	p := s.pieces[s.focus]
	if p == nil || p.Kind != "field" {
		return nil
	}
	s.reveal(p)
	s.draft = &words
	if valueOf(p, "number") != nil {
		return nil
	}
	set, _ := p.Content["set"].(string)
	s.acts = append(s.acts, Act{At: p.At, Set: set, To: words})
	return s.done()
}
