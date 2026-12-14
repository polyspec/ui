package a2ui

import (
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
			if !equal(clean(told), clean(step.Told)) {
				t.Errorf("%s, step %d tells %v, on the web %v", c.Name, i, told, step.Told)
			}
		}
	}
}
