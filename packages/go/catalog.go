package a2ui

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// kind says what the protocol does with a property.
type kind uint8

const (
	static   kind = iota // taken as it is
	dynamic              // a literal, a binding or a function call
	action               // an event or a function call that runs when it is invoked
	child                // the id of one component
	children             // a list of ids or a template
	checks               // validation rules
	group                // an object with properties of their own kinds
	list                 // an array of one kind
)

type shape struct {
	kind  kind
	truth bool // a dynamic value that is read as a boolean
	bare  bool // a binding or a call that does not say the type of its value
	keys  []string
	props map[string]*shape
	rest  *shape // the other properties of a group
	item  *shape
}

// Catalog holds the component types of one A2UI catalog.
type Catalog struct {
	ID         string
	components map[string]*shape
	functions  map[string]map[string]bool // the argument names of each declared function
	rules      *rulebook
}

// ordered is a JSON object that keeps the order of its keys: the protocol numbers repeated children in the order of the schema.
type ordered struct {
	keys []string
	vals map[string]any
}

func (o *ordered) get(k string) any {
	if o == nil {
		return nil
	}
	return o.vals[k]
}
func (o *ordered) has(k string) bool {
	if o == nil {
		return false
	}
	_, has := o.vals[k]
	return has
}
func (o *ordered) obj(k string) *ordered { v, _ := o.get(k).(*ordered); return v }
func (o *ordered) str(k string) string   { v, _ := o.get(k).(string); return v }
func (o *ordered) list(k string) []any   { v, _ := o.get(k).([]any); return v }

func parseOrdered(d *json.Decoder) (any, error) {
	t, err := d.Token()
	if err != nil {
		return nil, err
	}
	switch t {
	case json.Delim('{'):
		o := &ordered{vals: map[string]any{}}
		for d.More() {
			k, err := d.Token()
			if err != nil {
				return nil, err
			}
			v, err := parseOrdered(d)
			if err != nil {
				return nil, err
			}
			if _, has := o.vals[k.(string)]; !has {
				o.keys = append(o.keys, k.(string))
			}
			o.vals[k.(string)] = v
		}
		_, err = d.Token()
		return o, err
	case json.Delim('['):
		l := []any{}
		for d.More() {
			v, err := parseOrdered(d)
			if err != nil {
				return nil, err
			}
			l = append(l, v)
		}
		_, err = d.Token()
		return l, err
	}
	return t, nil
}

// ParseCatalog reads a catalog of the official format.
func ParseCatalog(data []byte) (*Catalog, error) {
	v, err := parseOrdered(json.NewDecoder(bytes.NewReader(data)))
	if err != nil {
		return nil, err
	}
	root, _ := v.(*ordered)
	c := &Catalog{ID: root.str("catalogId"), components: map[string]*shape{}, functions: map[string]map[string]bool{}}
	if c.ID == "" {
		return nil, fmt.Errorf("a2ui: a catalog needs a catalogId")
	}
	r := reader{defs: root.obj("$defs")}
	for _, name := range root.obj("components").keysOf() {
		s := r.shape(root.obj("components").obj(name), nil)
		if s.kind != group {
			s = &shape{kind: group, props: map[string]*shape{}}
		}
		c.components[name] = merge(s, mixin)
	}
	for _, name := range root.obj("functions").keysOf() {
		args := map[string]bool{}
		for _, k := range root.obj("functions").obj(name).obj("properties").obj("args").obj("properties").keysOf() {
			args[k] = true
		}
		c.functions[name] = args
	}
	c.rules = newRulebook(root)
	if c.rules.wrong != "" {
		return nil, fmt.Errorf("a2ui: %s", c.rules.wrong)
	}
	return c, nil
}

func (o *ordered) keysOf() []string {
	if o == nil {
		return nil
	}
	return o.keys
}

var (
	plain         = &shape{}
	accessibility = groupOf("label", &shape{kind: dynamic}, "description", &shape{kind: dynamic}, "live", plain, "hidden", &shape{kind: dynamic, truth: true})
	mixin         = groupOf("@accessibility", accessibility, "@checks", &shape{kind: checks})
	common        = map[string]*shape{
		"ComponentId": {kind: child}, "Child": {kind: child}, "ChildList": {kind: children}, "Action": {kind: action},
		"DynamicValue": {kind: dynamic}, "DynamicString": {kind: dynamic}, "DynamicNumber": {kind: dynamic}, "DynamicStringList": {kind: dynamic},
		"DynamicBoolean": {kind: dynamic, truth: true}, "DataBinding": {kind: dynamic, bare: true}, "FunctionCall": {kind: dynamic, bare: true},
		"AccessibilityAttributes": accessibility, "Checkable": groupOf("@checks", &shape{kind: checks}), "ComponentCommon": groupOf("@accessibility", accessibility),
	}
)

func groupOf(kv ...any) *shape {
	s := &shape{kind: group, props: map[string]*shape{}}
	for i := 0; i < len(kv); i += 2 {
		s.keys = append(s.keys, kv[i].(string))
		s.props[kv[i].(string)] = kv[i+1].(*shape)
	}
	return s
}

type reader struct{ defs *ordered }

// shape reads one schema; open holds the local definitions on the way to it, so that a definition inside itself ends.
func (r reader) shape(s *ordered, open []string) *shape {
	if s == nil {
		return plain
	}
	if ref := s.str("$ref"); ref != "" {
		name := ref[strings.LastIndexByte(ref, '/')+1:]
		if strings.HasPrefix(ref, "#") {
			for _, o := range open {
				if o == name {
					return plain
				}
			}
			return r.shape(r.defs.obj(name), append(open[:len(open):len(open)], name))
		}
		if known := common[name]; known != nil {
			return known
		}
		return plain
	}
	out := plain
	switch {
	case s.obj("properties") != nil || s.obj("additionalProperties") != nil:
		out = &shape{kind: group, props: map[string]*shape{}}
		for _, k := range s.obj("properties").keysOf() {
			out.keys = append(out.keys, k)
			out.props[k] = r.shape(s.obj("properties").obj(k), open)
		}
		if rest := s.obj("additionalProperties"); rest != nil {
			out.rest = r.shape(rest, open)
		}
	case s.obj("items") != nil:
		if ref := s.obj("items").str("$ref"); strings.HasSuffix(ref, "/CheckRule") {
			return &shape{kind: checks}
		}
		out = &shape{kind: list, item: r.shape(s.obj("items"), open)}
	}
	for _, part := range s.list("allOf") {
		p, _ := part.(*ordered)
		out = merge(out, r.shape(p, open))
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if options := s.list(key); len(options) > 0 {
			out = merge(out, r.union(options, open))
		}
	}
	return out
}

func (r reader) union(options []any, open []string) *shape {
	var given []any
	var shapes []*shape
	for _, o := range options {
		p, _ := o.(*ordered)
		if p.str("type") != "null" {
			given = append(given, o)
			shapes = append(shapes, r.shape(p, open))
		}
	}
	for _, k := range []kind{action, dynamic, children, checks} {
		for _, s := range shapes {
			if s.kind == k {
				return &shape{kind: k, truth: k == dynamic && booleans(given, shapes)}
			}
		}
	}
	out := plain
	for _, s := range shapes {
		out = merge(out, s)
	}
	return out
}

// booleans says whether a union of dynamic values can only hold a boolean.
func booleans(options []any, shapes []*shape) bool {
	some := false
	for i, s := range shapes {
		o, _ := options[i].(*ordered)
		switch {
		case s.truth || o.str("type") == "boolean":
			some = true
		case !s.bare:
			return false
		}
	}
	return some
}

func merge(a, b *shape) *shape {
	if a.kind == static {
		return b
	}
	if b.kind == static || a.kind != group || b.kind != group {
		return a
	}
	out := &shape{kind: group, props: map[string]*shape{}, keys: append([]string{}, a.keys...), rest: a.rest}
	if out.rest == nil {
		out.rest = b.rest
	}
	for k, s := range a.props {
		out.props[k] = s
	}
	for _, k := range b.keys {
		if old := out.props[k]; old != nil {
			out.props[k] = merge(old, b.props[k])
		} else {
			out.keys = append(out.keys, k)
			out.props[k] = b.props[k]
		}
	}
	return out
}
