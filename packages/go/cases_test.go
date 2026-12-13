package a2ui

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

// runner gives the operations of a case to the core and writes what the official core answers to them.
type runner struct {
	core  *Core
	ids   map[*Node]int
	nodes []*Node
	calls []any
	log   strings.Builder // every change, error and event in the order that the core gives them
}

func newRunner(catalogs ...[]byte) *runner {
	r := &runner{core: New(), ids: map[*Node]int{}}
	for _, catalog := range catalogs {
		c, err := ParseCatalog(catalog)
		if err != nil {
			panic(err)
		}
		r.core.AddCatalog(c)
	}
	for _, name := range []string{"strict", "group", "loose", "none", "agent"} {
		r.core.SetFunction(name, func(map[string]any) (any, error) { return nil, nil })
	}
	r.core.SetFunction("typed", func(a map[string]any) (any, error) { return a, nil })
	r.core.SetFunction("click", func(a map[string]any) (any, error) {
		r.calls = append(r.calls, map[string]any{"name": "click", "args": a})
		return nil, nil
	})
	word := func(v any) string {
		if v == nil {
			return ""
		}
		return text(v)
	}
	r.core.SetFunction("not", func(a map[string]any) (any, error) { return a["value"] != true, nil })
	r.core.SetFunction("empty", func(a map[string]any) (any, error) {
		switch v := a["value"].(type) {
		case nil:
			return true, nil
		case string:
			return v == "", nil
		case []any:
			return len(v) == 0, nil
		case map[string]any:
			return len(v) == 0, nil
		}
		return false, nil
	})
	r.core.SetFunction("eq", func(a map[string]any) (any, error) { return equal(clean(a["a"]), clean(a["b"])), nil })
	r.core.SetFunction("format", func(a map[string]any) (any, error) {
		values, _ := a["values"].(map[string]any)
		return regexp.MustCompile(`\{(\w+)\}`).ReplaceAllStringFunc(word(a["template"]), func(m string) string { return word(clean(values[m[1:len(m)-1]])) }), nil
	})
	r.core.SetFunction("fail", func(map[string]any) (any, error) { return nil, errors.New("fail") })
	r.core.SetFunction("openUrl", func(a map[string]any) (any, error) {
		r.calls = append(r.calls, map[string]any{"name": "openUrl", "args": a})
		return nil, nil
	})
	return r
}

// clean takes away the keys that hold nothing: a missing value and null are one.
func clean(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, w := range x {
			out[i] = clean(w)
		}
		return out
	case map[string]any:
		out := map[string]any{}
		for k, w := range x {
			if w = clean(w); w != nil {
				out[k] = w
			}
		}
		return out
	}
	return v
}

func (r *runner) tree(s *Surface) []any {
	out := []any{}
	var visit func(n *Node) int
	var value func(v any) any
	value = func(v any) any {
		switch x := v.(type) {
		case *Node:
			return map[string]any{"node": float64(visit(x))}
		case *Action:
			return map[string]any{"action": true}
		case Binding:
			b := map[string]any{"writable": x.Writable}
			if w := clean(x.Value); w != nil {
				b["value"] = w
			} else if !x.Writable {
				return nil
			}
			return b
		case []any:
			l := make([]any, len(x))
			for i, w := range x {
				l[i] = value(w)
			}
			return l
		case map[string]any:
			keys := []string{}
			for k := range x {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			o := map[string]any{}
			for _, k := range keys {
				if w := value(x[k]); w != nil {
					o[k] = w
				}
			}
			return o
		}
		return v
	}
	visit = func(n *Node) int {
		id, has := r.ids[n]
		if !has {
			id = len(r.ids)
			r.ids[n] = id
			r.nodes = append(r.nodes, n)
		}
		o := map[string]any{"n": float64(id), "id": n.Component, "type": n.Type, "state": string(n.State), "path": n.Path}
		out = append(out, o)
		o["props"] = value(map[string]any(n.Props))
		if m := clean(n.Metadata); m != nil {
			o["metadata"] = m
		}
		return id
	}
	if s != nil && s.Root() != nil {
		visit(s.Root())
	}
	return out
}

func (r *runner) apply(op map[string]any) map[string]any {
	known := len(r.nodes)
	r.calls = []any{}
	at := func(n any) (*Node, any) {
		node := r.nodes[int(n.(float64))]
		var v any = map[string]any(node.Props)
		for _, k := range op["at"].([]any) {
			v = v.(map[string]any)[k.(string)]
		}
		return node, v
	}
	var u Update
	if l, has := op["messages"].([]any); has {
		ms := []map[string]any{}
		for _, m := range l {
			ms = append(ms, m.(map[string]any))
		}
		u = r.core.Receive(ms...)
	} else if n, has := op["write"]; has {
		node, b := at(n)
		u = r.core.Write(node, b.(Binding), op["value"])
	} else {
		_, a := at(op["invoke"])
		u = r.core.Invoke(a.(*Action), op["metadata"])
	}
	for _, c := range u.Changes {
		fmt.Fprintln(&r.log, c.Kind, c.Node.Component, c.Node.Path)
	}
	for _, e := range u.Errors {
		fmt.Fprintln(&r.log, e.Code, e.Surface, e.Component, e.Path, e.Message)
	}
	updated, metadata, destroyed, codes, events := map[string]any{}, map[string]any{}, []any{}, []any{}, []any{}
	for _, c := range u.Changes {
		id, has := r.ids[c.Node]
		if !has || id >= known {
			continue
		}
		key := Number(float64(id))
		switch c.Kind {
		case Updated:
			updated[key] = 1.0
		case MetadataUpdated:
			metadata[key] = 1.0
		case Destroyed:
			destroyed = append(destroyed, float64(id))
		}
	}
	for _, d := range destroyed {
		delete(updated, Number(d.(float64)))
		delete(metadata, Number(d.(float64)))
	}
	sort.Slice(destroyed, func(i, j int) bool { return destroyed[i].(float64) < destroyed[j].(float64) })
	for _, e := range u.Errors {
		codes = append(codes, e.Code)
	}
	slices.SortFunc(codes, func(a, b any) int { return strings.Compare(a.(string), b.(string)) })
	codes = slices.CompactFunc(codes, func(a, b any) bool { return a == b })
	if e := u.Event; e != nil {
		o := map[string]any{"name": e.Name, "component": e.Component, "context": map[string]any{}, "metadata": e.Metadata}
		if e.Context != nil {
			o["context"] = e.Context
		}
		if e.UserMessage != "" {
			o["userMessage"] = e.UserMessage
		}
		events = append(events, clean(o))
	}
	s := r.core.Surface("s")
	out := map[string]any{"updated": updated, "metadata": metadata, "destroyed": destroyed, "errors": codes, "events": events, "calls": clean(r.calls), "tree": r.tree(s), "data": nil}
	if s != nil {
		out["data"] = clean(s.Data("/"))
	}
	return out
}

func TestCases(t *testing.T) {
	files, _ := filepath.Glob("../../tests/cases/*.json")
	if extra := os.Getenv("CASES"); extra != "" {
		files = append(files, extra)
	}
	if len(files) == 0 {
		t.Fatal("no cases")
	}
	for _, file := range files {
		data, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var f struct {
			Catalogs map[string]json.RawMessage
			Cases    []struct {
				Name, Catalog string
				Others        []string
				Steps         []struct{ Op, Expect map[string]any }
			}
		}
		if err := json.Unmarshal(data, &f); err != nil {
			t.Fatal(err)
		}
		steps, why, logs := 0, map[string]int{}, strings.Builder{}
		for _, c := range f.Cases {
			catalogs := [][]byte{f.Catalogs[c.Catalog]}
			for _, other := range c.Others {
				catalogs = append(catalogs, f.Catalogs[other])
			}
			r, again := newRunner(catalogs...), newRunner(catalogs...)
			for i, s := range c.Steps {
				got := r.apply(s.Op)
				if second := again.apply(s.Op); r.log.String() != again.log.String() || string(Canonical(got)) != string(Canonical(second)) {
					t.Fatalf("%s step %d: the same input gives another answer", c.Name, i)
				}
				fmt.Fprintf(&logs, "%s %d %s\n%s", c.Name, i, Canonical(got), r.log.String())
				r.log.Reset()
				again.log.Reset()
				bad := false
				unsure, _ := s.Expect["unsure"].([]any)
				for _, code := range unsure { // the official core gives no one answer for these, see tests/oracle/core.mjs
					for _, side := range []map[string]any{s.Expect, got} {
						side["errors"] = slices.DeleteFunc(side["errors"].([]any), func(c any) bool { return c == code })
					}
				}
				for _, k := range []string{"tree", "data", "events", "calls", "destroyed", "updated", "metadata", "errors"} {
					if a, b := string(Canonical(s.Expect[k])), string(Canonical(got[k])); a != b {
						bad = true
						if why[k]++; why[k] <= 9 {
							t.Errorf("%s step %d %s\nop   %.600s\nwant %s\ngot  %s", c.Name, i, k, Canonical(s.Op), around(a, b), around(b, a))
						}
						break
					}
				}
				if bad {
					break
				}
				steps++
			}
		}
		if out := os.Getenv("ANSWERS"); out != "" {
			if err := os.WriteFile(filepath.Join(out, filepath.Base(file)+".go.tmp"), []byte(logs.String()), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		t.Logf("%s: %d cases, %d equal steps, %v", filepath.Base(file), len(f.Cases), steps, why)
	}
}

// around cuts a text to the place where it leaves the other one.
func around(a, b string) string {
	i := 0
	for i < len(a) && i < len(b) && a[i] == b[i] {
		i++
	}
	return strings.ToValidUTF8(a[max(0, i-160):min(len(a), i+200)], "?")
}
