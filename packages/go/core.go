// Package a2ui resolves A2UI 1.0 messages to a tree of nodes that a renderer draws. It draws nothing and measures nothing.
package a2ui

// Function is a function of a catalog. An error gives the call no value and is reported.
type Function func(args map[string]any) (any, error)

// Error is a problem that the protocol reports to the agent.
type Error struct {
	Code, Surface, Message string
	Component, Path        string // the place in the tree, when it is an error of one
}

func (e *Error) Error() string { return e.Code + ": " + e.Message }

func fail(code, message string) *Error { return &Error{Code: code, Message: message} }

// Event is an invoked action that the agent receives.
type Event struct {
	Surface, Component, Name string
	Context                  map[string]any
	UserMessage              string
	Metadata                 any
	Takes                    map[string]any // the values that the context read, by their paths
}

// ChangeKind says what happened to a node.
type ChangeKind uint8

const (
	Created ChangeKind = iota
	Updated
	MetadataUpdated
	Destroyed
)

// Change names a node whose drawing has to follow.
type Change struct {
	Node *Node
	Kind ChangeKind
}

// Update is all that one call changed.
type Update struct {
	Changes []Change
	Errors  []Error
	Event   *Event
}

// Core holds the catalogs, the functions and the surfaces. It is not safe for calls from several goroutines at once.
type Core struct {
	catalogs  map[string]*Catalog
	functions map[string]Function
	surfaces  map[string]*Surface
	update    Update
}

// New returns a core without catalogs.
func New() *Core {
	return &Core{catalogs: map[string]*Catalog{}, functions: map[string]Function{}, surfaces: map[string]*Surface{}}
}

// AddCatalog makes a catalog known to the surfaces that name it.
func (c *Core) AddCatalog(catalog *Catalog) { c.catalogs[catalog.ID] = catalog }

// SetFunction gives a function its code.
func (c *Core) SetFunction(name string, f Function) { c.functions[name] = f }

// Surface returns a surface by its id, or nil.
func (c *Core) Surface(id string) *Surface { return c.surfaces[id] }

type component struct {
	id, kind string
	props    object
	metadata any
	catalog  *Catalog
}

// Surface is one tree of nodes over one data model.
type Surface struct {
	ID            string
	SendDataModel bool
	core          *Core
	catalog       *Catalog
	components    map[string]*component
	data          any
	root          *Node
	errors        map[told]bool // the errors of the tree now, each reported once while it lasts
	found         []told
	acting        bool
	cycles        map[place]int    // the cyclic nodes of each place
	told          map[place]string // the places that cannot be drawn and why
}

// Root returns the node of the component "root", or nil before it arrives.
func (s *Surface) Root() *Node { return s.root }

// Data returns the value at an absolute path.
func (s *Surface) Data(path string) any { return read(s.data, path) }

func (c *Core) take() Update {
	u := c.update
	c.update = Update{}
	return u
}

func (c *Core) report(surface string, err error) {
	e, ok := err.(*Error)
	if !ok {
		e = fail("EXECUTION_ERROR", err.Error())
	}
	c.update.Errors = append(c.update.Errors, Error{Code: e.Code, Surface: surface, Message: e.Message})
}

// Receive applies messages in order. A message that is wrong is reported and changes nothing.
func (c *Core) Receive(messages ...map[string]any) Update {
	for _, m := range messages {
		id, err := c.apply(m)
		if err != nil {
			c.report(id, err)
		} else if s := c.surfaces[id]; s != nil {
			s.settle()
		}
	}
	return c.take()
}

var envelope = []string{"createSurface", "updateComponents", "updateDataModel", "deleteSurface"}

func (c *Core) apply(m object) (string, error) {
	if v, _ := m["version"].(string); v != "1.0" {
		return "", fail("UNSUPPORTED_VERSION", "version "+string(Canonical(m["version"]))+" is not 1.0")
	}
	var name string
	for _, k := range envelope {
		if _, has := m[k]; has {
			if name != "" {
				return "", fail("VALIDATION_FAILED", "a message has one of "+name+" and "+k)
			}
			name = k
		}
	}
	body, _ := m[name].(object)
	id, _ := body["surfaceId"].(string)
	if name != "" {
		if why := messages.breaks(messages.calls[name], m, ""); why != "" {
			return id, invalid("the message: " + why)
		}
	}
	if name == "" || id == "" {
		return "", fail("VALIDATION_FAILED", "a message needs a known kind and a surfaceId")
	}
	s := c.surfaces[id]
	if (s == nil) != (name == "createSurface") {
		if name == "deleteSurface" {
			return id, nil // gone is gone
		}
		if s == nil {
			return id, fail("INTEGRITY_ERROR", "there is no surface '"+id+"'")
		}
		return id, fail("INTEGRITY_ERROR", "surface '"+id+"' already exists")
	}
	switch name {
	case "createSurface":
		catalog, _ := body["catalogId"].(string)
		send, _ := body["sendDataModel"].(bool)
		s = &Surface{ID: id, SendDataModel: send, core: c, catalog: c.catalogs[catalog], components: map[string]*component{}, data: object{}, errors: map[told]bool{}, cycles: map[place]int{}}
		if catalog != "" && s.catalog == nil {
			return id, fail("CATALOG_NOT_FOUND", "there is no catalog '"+catalog+"'")
		}
		if d, has := body["dataModel"].(object); has {
			s.data = d
		}
		if l, has := body["components"]; has {
			if err := s.define(l); err != nil {
				return id, err
			}
		}
		c.surfaces[id] = s
	case "updateComponents":
		return id, s.define(body["components"])
	case "updateDataModel":
		path, _ := body["path"].(string)
		if !pointer(path) {
			return id, invalid("'" + path + "' is no path")
		}
		data, err := write(s.data, path, body["value"])
		if err != nil {
			return id, err
		}
		s.data = data
	case "deleteSurface":
		if s.root != nil {
			s.root.destroy()
		}
		delete(c.surfaces, id)
	}
	return id, nil
}

// define checks every component before it changes one.
func (s *Surface) define(list any) error {
	l, ok := list.([]any)
	if !ok {
		return fail("VALIDATION_FAILED", "components is no list")
	}
	next := make([]*component, len(l))
	seen := make(map[string]bool, len(l))
	for i, v := range l {
		o, _ := v.(object)
		id, _ := o["id"].(string)
		kind, _ := o["component"].(string)
		if seen[id] {
			return fail("INTEGRITY_ERROR", "component '"+id+"' comes twice in one message")
		}
		seen[id] = true
		if id == "" {
			return invalid("a component needs an id")
		}
		n := &component{id: id, kind: kind, props: make(object, len(o)), metadata: o["@metadata"], catalog: s.catalog}
		if c, has := o["@catalogId"].(string); has {
			if n.catalog = s.core.catalogs[c]; n.catalog == nil {
				return fail("CATALOG_NOT_FOUND", "there is no catalog '"+c+"'")
			}
		}
		if n.catalog == nil {
			return fail("CATALOG_NOT_FOUND", "component '"+id+"' names no catalog, and its surface has none")
		}
		if c, has := o["@catalogId"]; has && !isText(c) {
			return invalid("the catalog of component '" + id + "' is no text")
		}
		check := checker{core: s.core, home: s.catalog, own: n.catalog}
		if err := check.component(id, kind, o); err != nil {
			return err
		}
		for k, p := range o {
			if k != "id" && k != "component" && k != "@metadata" && k != "@catalogId" {
				n.props[k] = p
			}
		}
		next[i] = n
	}
	for e := range s.errors {
		if seen[e.Component] {
			delete(s.errors, e) // the new properties tell their errors again
		}
	}
	for _, n := range next {
		// The same type keeps the component, and with it its nodes.
		if old := s.components[n.id]; old != nil && old.kind == n.kind && old.catalog == n.catalog {
			old.props, old.metadata = n.props, n.metadata
		} else {
			s.components[n.id] = n
		}
	}
	return nil
}

// Write stores what a person entered at the path of a writable binding.
func (c *Core) Write(n *Node, b Binding, value any) Update {
	if !b.Writable || n.destroyed {
		c.report(n.surface.ID, fail("READ_ONLY", "the property is not bound to a path, or its node is gone"))
		return c.take()
	}
	data, err := write(n.surface.data, b.Path, value)
	if err != nil {
		c.report(n.surface.ID, err)
		return c.take()
	}
	n.surface.data = data
	n.surface.settle()
	return c.take()
}

// Invoke runs an action with the data of now: an event is returned for the agent, a function runs here.
func (c *Core) Invoke(a *Action, metadata any) Update {
	n := a.node
	if n.destroyed {
		return c.take()
	}
	s := n.surface
	s.acting = true
	call, isCall := a.raw["functionCall"]
	if isCall {
		n.eval(call, 0)
	} else if e, ok := a.raw["event"].(object); ok {
		c.update.Event = n.event(e, metadata)
	}
	s.acting = false
	s.flush()
	s.settle()
	return c.take()
}

func (n *Node) event(e object, metadata any) *Event {
	name, _ := e["name"].(string)
	if name == "" {
		n.note("INVALID_ACTION", "an event needs a name")
		return nil
	}
	out := &Event{Surface: n.surface.ID, Component: n.Component, Name: name, Metadata: metadata}
	if given, ok := e["context"].(object); ok {
		out.Context, out.Takes = make(object, len(given)), object{}
		for _, k := range sorted(given) {
			v, ok := n.eval(given[k], 0)
			if !ok {
				return nil
			}
			out.Context[k] = v
			if b, _ := given[k].(object); b != nil {
				if path, ok := b["@path"].(string); ok {
					out.Takes[join(n.Path, path)] = v
				}
			}
		}
	}
	if raw, has := e["userMessage"]; has {
		v, ok := n.eval(raw, 0)
		text, isText := v.(string)
		if !ok {
			return nil
		}
		if v != nil && !isText {
			n.note("INVALID_ACTION", "userMessage is no text")
			return nil
		}
		out.UserMessage = text
	}
	return out
}

func isText(v any) bool {
	_, ok := v.(string)
	return ok
}
