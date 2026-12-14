package a2ui

import (
	"maps"
	"slices"
	"testing"
)

// Every screen gives the components that the official resolver gives on the web after every step, and the application is told the same.
func TestScreens(t *testing.T) {
	components, catalog := contract(t, "contracts/ui/components.json", nil), contract(t, "contracts/ui/catalog.json", nil)
	var cases []struct {
		Name  string
		Steps []struct {
			Messages []map[string]any
			Acts     []struct {
				At, Set    string
				To, Action any
				Held       bool
			}
			Give  any
			Taken bool
			Then  Element
			Told  []any
			Asks  map[string]any
		}
	}
	contract(t, "tests/screen/cases.json", &cases)
	for _, c := range cases {
		s, err := NewScreen("s", components, catalog)
		if err != nil {
			t.Fatal(err)
		}
		s.Element()
		for i, step := range c.Steps {
			s.Receive(step.Messages...)
			if step.Give != nil {
				s.Give(step.Give)
			}
			told, events := []any{}, []*Event{}
			for _, act := range step.Acts {
				done, _ := s.Do(Act(act))
				for _, d := range done {
					if d.Event != nil {
						context := d.Event.Context
						if context == nil {
							context = map[string]any{}
						}
						takes := d.Event.Takes
						if takes == nil {
							takes = map[string]any{}
						}
						told = append(told, map[string]any{"event": d.Event.Name, "context": context, "takes": takes})
						events = append(events, d.Event)
					} else {
						told = append(told, map[string]any{"path": d.Path, "value": d.Value})
					}
				}
			}
			for _, e := range events {
				if step.Taken {
					s.Taken(e)
				}
			}
			got := s.Element()
			if (got == nil) != (step.Then == nil) || (got != nil && !equal(clean(got), clean(step.Then))) {
				t.Errorf("%s, step %d:\n%v\non the web\n%v", c.Name, i, got, step.Then)
			}
			asks := map[string]any{}
			for at := range s.nodes {
				if e := s.Asks(at); e != nil && named(got, at) {
					context := e.Context
					if context == nil {
						context = map[string]any{}
					}
					asks[at] = map[string]any{"event": e.Name, "context": context}
				}
			}
			if !equal(clean(asks), clean(step.Asks)) {
				t.Errorf("%s, step %d asks %v, on the web %v", c.Name, i, asks, step.Asks)
			}
			if !equal(clean(told), clean(step.Told)) {
				t.Errorf("%s, step %d tells %v, on the web %v", c.Name, i, told, step.Told)
			}
		}
	}
}

// named tells whether the element at is in e, also in what its props hold.
func named(e any, at string) bool {
	switch e := e.(type) {
	case map[string]any:
		return e["id"] == at || slices.ContainsFunc(slices.Collect(maps.Values(e)), func(v any) bool { return named(v, at) })
	case []any:
		return slices.ContainsFunc(e, func(v any) bool { return named(v, at) })
	}
	return false
}
