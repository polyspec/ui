package a2ui

import (
	"encoding/json"
	"maps"
	"slices"
	"strconv"
)

// Told is what the application is told: a person changed the value at a path of the data, or ran an action, which gives an event.
type Told struct {
	Path  string
	Value any
	Event *Event
}

// A Screen is one of an application: its A2UI messages and its data as components, and what is done to them as writes and events
// (docs/spec/screen.md).
type Screen struct {
	ID    string
	core  *Core
	given any                          // the data as the application gave it
	props map[string]map[string]string // the type of every property of every component
	nodes map[string]*Node
	// written are the paths of the values that a person writes.
	written map[string]bool
}

// NewScreen gives a screen without a component. The components and the catalog are the contracts of the kit.
func NewScreen(id string, components, catalog []byte) (*Screen, error) {
	c, err := ParseCatalog(catalog)
	if err != nil {
		return nil, err
	}
	var known map[string]struct {
		Props map[string]struct{ Type string }
	}
	if err := json.Unmarshal(components, &known); err != nil {
		return nil, err
	}
	s := &Screen{ID: id, core: New(), props: map[string]map[string]string{}}
	s.core.AddCatalog(c)
	for name, c := range known {
		s.props[name] = map[string]string{}
		for k, p := range c.Props {
			s.props[name][k] = p.Type
		}
	}
	return s, nil
}

// Receive takes messages of A2UI in their order and gives what is wrong with them.
func (s *Screen) Receive(messages ...map[string]any) []Error {
	for _, m := range messages {
		if c, _ := m["createSurface"].(map[string]any); c != nil && c["surfaceId"] == s.ID {
			s.given = c["dataModel"]
		}
	}
	return s.core.Receive(messages...).Errors
}

// Give takes the whole data of the application. What a person wrote stays where the application changed nothing.
func (s *Screen) Give(data any) []Error {
	v := kept(s.given, data, s.data("/"))
	s.given = data
	return s.write("/", v)
}

// Taken tells that the application did what an event asked for: what the event took is the data of the application again, unless a
// person changed it since.
func (s *Screen) Taken(e *Event) []Error {
	var wrong []Error
	for _, path := range slices.Sorted(maps.Keys(e.Takes)) {
		if equal(s.data(path), e.Takes[path]) {
			wrong = append(wrong, s.write(path, read(s.given, path))...)
		}
	}
	return wrong
}

func (s *Screen) data(path string) any {
	if surface := s.core.Surface(s.ID); surface != nil {
		return surface.Data(path)
	}
	return nil
}

func (s *Screen) write(path string, v any) []Error {
	return s.core.Receive(map[string]any{"version": "1.0", "updateDataModel": map[string]any{"surfaceId": s.ID, "path": path, "value": v}}).Errors
}

// kept gives the data that an application gives after before, with what a person wrote into now where the application changed nothing.
func kept(before, after, now any) any {
	switch after := after.(type) {
	case map[string]any:
		old, ok := before.(map[string]any)
		held, is := now.(map[string]any)
		if !ok || !is {
			break
		}
		out := make(map[string]any, len(after))
		for k, v := range after {
			if was, ok := old[k]; ok {
				v = kept(was, v, held[k])
			}
			out[k] = v
		}
		return out
	case []any:
		old, ok := before.([]any)
		held, is := now.([]any)
		if !ok || !is {
			break
		}
		out := make([]any, len(after))
		for i, row := range after {
			key, at := rowKey(row), i
			if key != nil {
				at = slices.IndexFunc(old, func(r any) bool { return equal(rowKey(r), key) })
			}
			if out[i] = row; at >= 0 && at < len(old) && at < len(held) && (key != nil || rowKey(old[at]) == nil) {
				out[i] = kept(old[at], row, held[at])
			}
		}
		return out
	}
	if now != nil && equal(before, after) {
		return now
	}
	return after
}

func rowKey(row any) any {
	o, _ := row.(map[string]any)
	return o["key"]
}

func nameOf(id, path string) string {
	if path == "" || path == "/" {
		return id
	}
	return id + "@" + path
}

// Element gives the components of now, or nil before the root has arrived.
func (s *Screen) Element() Element {
	s.nodes = map[string]*Node{}
	surface := s.core.Surface(s.ID)
	if surface == nil || surface.Root() == nil {
		return nil
	}
	names := map[*Node]string{}
	var each func(v any)
	each = func(v any) {
		switch v := v.(type) {
		case *Node:
			own := nameOf(v.Component, v.Path)
			name := own
			for n := 2; s.nodes[name] != nil; n++ {
				name = own + "#" + strconv.Itoa(n)
			}
			s.nodes[name], names[v] = v, name
			for _, k := range s.named(v) {
				each(v.Props[k])
			}
		case []any:
			for _, c := range v {
				each(c)
			}
		}
	}
	each(surface.Root())
	s.written = map[string]bool{}
	for _, n := range s.nodes {
		if b, _ := n.Props["value"].(Binding); b.Writable && s.props[n.Type]["change"] != "" {
			s.written[b.Path] = true
		}
	}
	return s.build(surface.Root(), names, true)
}

func (s *Screen) named(n *Node) []string {
	if n.State != Resolved {
		return nil
	}
	return slices.Sorted(maps.Keys(s.props[n.Type]))
}

func (s *Screen) build(n *Node, names map[*Node]string, root bool) Element {
	if n.State != Resolved {
		return nil
	}
	props := map[string]any{}
	for _, k := range s.named(n) {
		v := n.Props[k]
		if b, ok := v.(Binding); ok {
			v = b.Value
		}
		if v == nil {
			continue
		}
		switch s.props[n.Type][k] {
		case "action":
			v = map[string]any{"of": names[n], "run": k}
		case "child":
			c, _ := v.(*Node)
			if c == nil {
				continue
			}
			e := s.build(c, names, false)
			if e == nil {
				continue
			}
			v = e
		case "children":
			list := []any{}
			for _, c := range v.([]any) {
				if c, _ := c.(*Node); c != nil {
					if e := s.build(c, names, false); e != nil {
						list = append(list, e)
					}
				}
			}
			if k == "children" && len(list) == 0 && !root {
				return nil
			}
			v = list
		default:
			if a, _ := v.(string); k == "anchor" && s.nodes[nameOf(a, n.Path)] != nil {
				v = nameOf(a, n.Path)
			}
		}
		props[k] = v
	}
	e := Element{"component": n.Type, "id": names[n], "props": props}
	if w, ok := n.Props["weight"].(float64); ok {
		e["weight"] = w
	}
	return e
}

// Asks gives the event that the element at would give now, the first of action, change, done and remove that it has, without the values
// that a person writes, or nil for an element that gives none.
func (s *Screen) Asks(at string) *Event {
	n := s.nodes[at]
	if n == nil || n.State != Resolved {
		return nil
	}
	for _, name := range []string{"action", "change", "done", "remove"} {
		a, _ := n.Props[name].(*Action)
		if a == nil {
			continue
		}
		e, ok := a.raw["event"].(object)
		if !ok {
			return nil
		}
		e = maps.Clone(e)
		if given, ok := e["context"].(object); ok {
			left := object{}
			for k, v := range given {
				if b, _ := v.(object); b != nil {
					if path, ok := b["@path"].(string); ok && s.written[join(n.Path, path)] {
						continue
					}
				}
				left[k] = v
			}
			e["context"] = left
		}
		return s.core.Invoke(&Action{node: n, raw: object{"event": e}}, nil).Event
	}
	return nil
}

// Do does what a person did and gives what the application is told, and what went wrong.
func (s *Screen) Do(acts ...Act) ([]Told, []Error) {
	var told []Told
	var wrong []Error
	for _, act := range acts {
		if act.Set == "" {
			way, _ := act.Action.(map[string]any)
			of, _ := way["of"].(string)
			run, _ := way["run"].(string)
			if n := s.nodes[of]; n != nil {
				if a, _ := n.Props[run].(*Action); a != nil {
					done := s.core.Invoke(a, nil)
					wrong = append(wrong, done.Errors...)
					if done.Event != nil {
						if run != "action" {
							done.Event.Takes = nil
						}
						told = append(told, Told{Event: done.Event})
					}
				}
			}
			continue
		}
		if n := s.nodes[act.At]; n != nil {
			if b, _ := n.Props[act.Set].(Binding); b.Writable {
				done := s.core.Write(n, b, act.To)
				wrong = append(wrong, done.Errors...)
				if len(done.Errors) == 0 {
					told = append(told, Told{Path: b.Path, Value: act.To})
					if act.Held {
						continue
					}
					more, errors := s.Do(Act{At: act.At, Action: map[string]any{"of": act.At, "run": "change"}})
					told, wrong = append(told, more...), append(wrong, errors...)
				}
			}
		}
	}
	return told, wrong
}
