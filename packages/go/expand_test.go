package a2ui

import (
	"encoding/json"
	"os"
	"testing"
)

func value(p *Piece) map[string]any {
	o := map[string]any{"piece": p.Kind, "at": p.At, "css": p.CSS}
	states := map[string]any{}
	if p.Hover != nil {
		states["hover"] = p.Hover
	}
	if p.Focus != nil {
		states["focus"] = p.Focus
	}
	if len(states) > 0 {
		o["states"] = states
	}
	if p.Content != nil {
		o["content"] = p.Content
	}
	if len(p.Children) > 0 {
		list := make([]any, len(p.Children))
		for i, c := range p.Children {
			list[i] = value(c)
		}
		o["children"] = list
	}
	return o
}

func contract(t testing.TB, name string, into any) []byte {
	data, err := os.ReadFile("../../" + name)
	if err != nil {
		t.Fatal(err)
	}
	if into != nil {
		if err := json.Unmarshal(data, into); err != nil {
			t.Fatal(err)
		}
	}
	return data
}

// The cases are written by the web package, so a difference is a difference between the languages.
func TestExpand(t *testing.T) {
	x, err := NewExpander(contract(t, "contracts/ui/components.json", nil), contract(t, "contracts/ui/tokens.json", nil))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Element map[string]any
		Piece   any
	}
	contract(t, "tests/pieces/cases.json", &cases)
	if len(cases) < 500 {
		t.Fatalf("only %d cases", len(cases))
	}
	for i, c := range cases {
		p, err := x.Expand(c.Element)
		var got any
		if err == nil {
			got = clean(value(p))
		}
		if g, w := string(Canonical(got)), string(Canonical(c.Piece)); g != w {
			t.Errorf("case %d %s (%v)\n got %s\nwant %s", i, Canonical(c.Element), err, g, w)
		}
	}
}
