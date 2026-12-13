package a2ui

import (
	"errors"
	"slices"
	"strconv"
	"strings"
)

// State says whether a node can be drawn.
type State string

const (
	Resolved    State = "resolved"
	Pending     State = "pending"      // its component has not arrived
	UnknownType State = "unknown-type" // its catalog does not know its type
	Cyclic      State = "cyclic"       // it is inside itself
)

// Binding is the value of a dynamic property. A writable one names the absolute path that Write stores at.
type Binding struct {
	Value    any
	Path     string
	Writable bool
}

// Action is a property that Invoke runs.
type Action struct {
	node *Node
	raw  object
}

// Node is one place of the tree. It stays the same object while its component, its type and its place stay.
type Node struct {
	Component string // the id of its component
	Type      string
	Path      string // the data path that its relative paths start from
	State     State
	// Props holds Binding, *Node, *Action, or plain JSON, also inside lists and objects. It is replaced when a value changes.
	Props    map[string]any
	Metadata any

	surface   *Surface
	model     *component
	parent    *Node
	children  map[edge]*Node
	order     []edge // the children as they come in the tree
	destroyed bool
}

// edge is the place of a child: the property, the component, the data and its number among equal ones of the parent.
type edge struct {
	slot, component, path string
	nth                   int
}

// place is a component with the data it shows.
type place struct{ component, path string }

const maxChildren = 10000

// told is an error of one node. A node tells it once while it lasts.
type told struct {
	node *Node
	Error
}

func (n *Node) note(code, message string) {
	s := n.surface
	e := told{n, Error{code, s.ID, message, n.Component, n.Path}}
	for _, f := range s.found {
		if f == e {
			return
		}
	}
	s.found = append(s.found, e)
}

// flush reports what is found outside of the tree.
func (s *Surface) flush() {
	for _, e := range s.found {
		s.core.update.Errors = append(s.core.update.Errors, e.Error)
	}
	s.found = nil
}

func (s *Surface) change(n *Node, k ChangeKind) {
	s.core.update.Changes = append(s.core.update.Changes, Change{n, k})
}

// settle brings the tree to the components and the data of now.
func (s *Surface) settle() {
	model := s.components["root"]
	if s.root != nil && s.root.model != model {
		s.root.destroy()
		s.root = nil
	}
	if model != nil {
		if s.root == nil {
			s.root = s.node("root", "/", nil, model)
		}
		s.root.resolve()
	}
	for _, e := range s.found {
		if !s.errors[e] {
			s.core.update.Errors = append(s.core.update.Errors, e.Error)
		}
	}
	clear(s.errors)
	for _, e := range s.found {
		s.errors[e] = true
	}
	s.found = nil
}

func (s *Surface) node(id, path string, parent *Node, model *component) *Node {
	n := &Node{Component: id, Path: path, surface: s, model: model, parent: parent, Type: "Placeholder"}
	n.State = n.stateOf(model)
	if model != nil && n.State != Cyclic {
		n.Type = model.kind
	}
	s.change(n, Created)
	at := place{id, path}
	switch n.State {
	case Resolved:
		delete(s.told, at)
	case UnknownType:
		s.once(at, "UNKNOWN_COMPONENT_TYPE", "component '"+id+"' has the type '"+n.Type+"', which its catalog does not know")
	case Cyclic:
		s.cycles[at]++
		s.once(at, "CYCLIC_REFERENCE", "component '"+id+"' at '"+path+"' is inside itself")
	}
	return n
}

// once tells that a place of the tree cannot be drawn, until a node of it resolves.
func (s *Surface) once(at place, code, message string) {
	if s.told[at] == code {
		return
	}
	if s.told == nil {
		s.told = map[place]string{}
	}
	s.told[at] = code
	s.core.update.Errors = append(s.core.update.Errors, Error{code, s.ID, message, at.component, at.path})
}

func (n *Node) stateOf(model *component) State {
	for p := n.parent; p != nil; p = p.parent {
		if p.Component == n.Component && p.Path == n.Path {
			return Cyclic
		}
	}
	if model == nil {
		return Pending
	}
	if model.catalog == nil || model.catalog.components[model.kind] == nil {
		return UnknownType
	}
	return Resolved
}

func (n *Node) destroy() {
	for _, e := range n.order {
		n.children[e].destroy()
	}
	n.destroyed = true
	if at := (place{n.Component, n.Path}); n.State == Cyclic {
		if n.surface.cycles[at]--; n.surface.cycles[at] == 0 {
			delete(n.surface.cycles, at)
			delete(n.surface.told, at) // a cycle that comes back is told again
		}
	}
	n.surface.change(n, Destroyed)
}

// pass is one resolution of one node.
type pass struct {
	*Node
	next  map[edge]*Node
	order []edge
	nth   map[place]int // how often the node has named a place
}

func (n *Node) resolve() {
	fresh := n.Props == nil
	if n.model != nil && n.State != Cyclic && !equal(n.Metadata, n.model.metadata) {
		n.Metadata = n.model.metadata
		if !fresh {
			n.surface.change(n, MetadataUpdated)
		}
	}
	if n.State != Resolved {
		if fresh {
			n.Props = object{}
		}
		return
	}
	p := &pass{Node: n, next: make(map[edge]*Node, len(n.children)), nth: map[place]int{}}
	props := p.group(n.model.props, n.model.catalog.components[n.model.kind], "", n.Props)
	for _, e := range n.order {
		if c := n.children[e]; p.next[e] != c {
			c.destroy()
		}
	}
	n.children, n.order = p.next, p.order
	for _, e := range n.order {
		n.children[e].resolve()
	}
	if fresh {
		n.Props = props
	} else if !equal(n.Props, props) {
		n.Props = props
		n.surface.change(n, Updated)
	}
}

func (p *pass) group(raw object, s *shape, slot string, old any) object {
	was, _ := old.(object)
	out := make(object, len(raw))
	each := func(k string, ks *shape) {
		if v, has := raw[k]; has {
			if ks.kind == checks {
				if rules, ok := v.([]any); ok {
					p.check(rules, out)
					return
				}
			}
			at := k
			if slot != "" {
				at = slot + "." + k
			}
			out[k] = p.value(v, ks, at, was[k])
		}
	}
	for _, k := range s.keys {
		each(k, s.props[k])
	}
	for _, k := range sorted(raw) {
		if s.props[k] == nil {
			rest := s.rest
			if rest == nil {
				rest = plain
			}
			each(k, rest)
		}
	}
	return out
}

func (p *pass) value(raw any, s *shape, slot string, old any) any {
	switch s.kind {
	case dynamic:
		if raw == nil && !s.truth {
			return Binding{}
		}
		b := Binding{}
		b.Value, _ = p.eval(raw, 0) // a part that fails is empty, the rest stays
		if s.truth {
			b.Value = truth(b.Value)
		}
		if path, ok := bound(raw); ok {
			b.Path, b.Writable = join(p.Path, path), true
		}
		return b
	case action:
		o, ok := raw.(object)
		if !ok {
			return raw
		}
		if a, had := old.(*Action); had && equal(a.raw, o) {
			return a
		}
		return &Action{p.Node, o}
	case child:
		if id, ok := raw.(string); ok && id != "" {
			return p.child(slot, id, p.Path)
		}
	case children:
		switch x := raw.(type) {
		case []any:
			out := make([]any, min(len(x), maxChildren))
			for i := range out {
				out[i] = x[i]
				if id, ok := x[i].(string); ok && id != "" {
					out[i] = p.child(slot, id, p.Path)
				}
			}
			return out
		case object:
			id, _ := x["componentId"].(string)
			path, _ := x["path"].(string)
			if id == "" || path == "" {
				return raw
			}
			path = join(p.Path, path)
			items, _ := read(p.surface.data, path).([]any)
			out := make([]any, min(len(items), maxChildren))
			for i := range out {
				out[i] = p.child(slot, id, join(path, strconv.Itoa(i)))
			}
			return out
		}
	case group:
		if o, ok := raw.(object); ok {
			return p.group(o, s, slot, old)
		}
	case list:
		if l, ok := raw.([]any); ok {
			was, _ := old.([]any)
			out := make([]any, len(l))
			for i, v := range l {
				var o any
				if i < len(was) {
					o = was[i]
				}
				out[i] = p.value(v, s.item, slot+"["+strconv.Itoa(i)+"]", o)
			}
			return out
		}
	}
	return raw
}

func (p *pass) child(slot, id, path string) *Node {
	p.nth[place{id, path}]++
	e := edge{slot, id, path, p.nth[place{id, path}]}
	s := p.surface
	model := s.components[id]
	c := p.children[e]
	if c == nil || c.model != model {
		c = s.node(id, path, p.Node, model)
	}
	p.next[e] = c
	p.order = append(p.order, e)
	return c
}

// check gives the results of validation rules to the properties of their component.
func (p *pass) check(rules []any, out object) {
	valid, messages, results := true, []any{}, []any{}
	for _, r := range rules {
		rule, _ := r.(object)
		condition, has := rule["condition"]
		if !has {
			condition = r
		}
		message, named := rule["message"].(string)
		_, isPath := bound(condition)
		if !named {
			message = "Validation failed"
		}
		v, _ := p.eval(condition, 0)
		result := object{"valid": false, "message": message, "severity": "error"}
		if o, isObject := v.(object); isObject {
			if given, has := o["valid"]; has {
				result["valid"] = given == true
				if own := o["message"]; own != nil && (isPath || !named) {
					result["message"] = text(own)
				}
				if c, isText := o["code"].(string); isText {
					result["code"] = c
				}
				if o["severity"] == "warning" || o["severity"] == "info" {
					result["severity"] = o["severity"]
				}
			} else {
				result["valid"] = true
			}
		} else {
			result["valid"] = v != nil && v != false && v != "" && v != 0.0
		}
		if result["valid"] == true {
			continue
		}
		results = append(results, result)
		if result["severity"] == "error" {
			valid = false
			messages = append(messages, result["message"])
		}
	}
	out["isValid"], out["validationErrors"], out["validationResults"] = valid, messages, results
}

// bound gives the path of a data binding.
func bound(raw any) (string, bool) {
	o, _ := raw.(object)
	path, ok := o["@path"].(string)
	if _, template := o["componentId"]; template {
		return "", false
	}
	return path, ok
}

// maxDepth is how deep the parts of a dynamic value may nest, as in the official core.
const maxDepth = 1000

// live says whether a value has something to resolve in it.
func live(raw any) bool {
	switch x := raw.(type) {
	case []any:
		return slices.ContainsFunc(x, live)
	case object:
		for k, v := range x {
			if strings.HasPrefix(k, "@") || live(v) {
				return true
			}
		}
	}
	return false
}

// eval gives the value of a dynamic property, where a part that failed is null; false says that one did.
func (n *Node) eval(raw any, depth int) (any, bool) {
	if depth > maxDepth {
		n.note("EXPRESSION_ERROR", "a value is nested too deep")
		return nil, false
	}
	if !live(raw) {
		return raw, true
	}
	switch x := raw.(type) {
	case []any:
		out := make([]any, len(x))
		all := true
		for i, v := range x {
			w, ok := n.eval(v, depth+1)
			out[i], all = w, all && ok
		}
		return out, all
	case object:
		if path, ok := bound(x); ok {
			return read(n.surface.data, join(n.Path, path)), true
		}
		if name, ok := x["@call"].(string); ok {
			return n.call(name, x, depth)
		}
		out, all := make(object, len(x)), true
		for _, k := range sorted(x) {
			v := x[k]
			if strings.HasPrefix(k, "@@") {
				k = k[1:]
			} else if strings.HasPrefix(k, "@") {
				n.note("INVALID_RESERVED_KEY", "'"+k+"' is reserved by the protocol")
				return nil, false
			}
			w, ok := n.eval(v, depth+1)
			out[k], all = w, all && ok
		}
		return out, all
	}
	return raw, true
}

func (n *Node) call(name string, call object, depth int) (any, bool) {
	given, _ := call["args"].(object)
	catalog, err := n.allow(name, call, given)
	if err != nil {
		n.note(err.Code, name+": "+err.Error())
		return nil, false
	}
	args, all := make(object, len(given)), true
	for _, k := range sorted(given) {
		v, ok := n.eval(given[k], depth+1)
		args[k], all = v, all && ok
		if !ok && n.surface.acting {
			break // an action stops at its first failure
		}
	}
	if !all {
		return nil, false
	}
	v, err := n.run(name, catalog.rules, args)
	if err != nil {
		n.note(err.Code, name+": "+err.Error())
		return nil, false
	}
	return v, true
}

// allow checks a call before anything of it runs.
func (n *Node) allow(name string, call, args object) (*Catalog, *Error) {
	catalog := n.model.catalog
	if id, has := call["catalogId"].(string); has {
		catalog = n.surface.core.catalogs[id]
	}
	if catalog == nil {
		return nil, fail("CATALOG_ERROR", "its catalog is not known")
	}
	declared, has := catalog.functions[name]
	if name == "@index" {
		declared, has = map[string]bool{"offset": true}, true
	}
	for _, k := range sorted(args) {
		if has && !declared[k] {
			return nil, fail("EXPRESSION_ERROR", "it has no argument '"+k+"'")
		}
	}
	return catalog, nil
}

func (n *Node) run(name string, b *rulebook, args object) (any, *Error) {
	if name == "@index" {
		if why := b.breaks(b.common["@index"], args, "/args"); why != "" {
			return nil, fail("EXPRESSION_ERROR", why)
		}
		for p := n; p != nil; p = p.parent {
			if i, ok := index(p.Path[strings.LastIndexByte(p.Path, '/')+1:]); ok {
				offset, _ := toNumber(args["offset"])
				return float64(i) + offset, nil
			}
		}
		return nil, n.failed(errors.New("it works only inside a template"))
	}
	f := n.surface.core.functions[name]
	if f == nil {
		return nil, fail("EXPRESSION_ERROR", "it has no code")
	}
	if r, known := b.calls[name]; known {
		if b.byHand[name] && !n.surface.acting {
			return nil, fail("EXPRESSION_ERROR", "it runs only in an action of a person")
		}
		args, _ = b.ready(r, args).(object)
		if why := b.breaks(r, args, "/args"); why != "" {
			return nil, fail("EXPRESSION_ERROR", why)
		}
	}
	v, err := f(args)
	if err != nil {
		return nil, n.failed(err)
	}
	return v, nil
}

// failed gives the error of a function that ran and failed.
func (n *Node) failed(err error) *Error {
	if n.surface.acting {
		return fail("EXECUTION_ERROR", err.Error())
	}
	return fail("EXPRESSION_ERROR", err.Error())
}

func text(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	return string(Canonical(v))
}
