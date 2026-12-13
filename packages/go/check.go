package a2ui

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
)

// A catalog says what a component may hold. The rules are the ones of the official core, which reads a part of JSON Schema.

type ruleKind uint8

const (
	anything ruleKind = iota
	never             // a reference to nothing
	word              // a string
	number
	numeric // what ECMAScript turns into a number
	boolean
	array
	record // an object, or any other properties when it is open
	one    // one of some values
	either // at least one of some rules, or exactly one
	every  // all of some rules
)

// rule is one schema. Rules name each other by their number, since a schema may hold itself.
type rule struct {
	kind     ruleKind
	uri      bool // a string without space inside
	whole    bool // a number without a fraction
	low      float64
	high     float64 // the least and the most of a number, a length or a count
	above    float64
	below    float64
	unique   bool
	closed   bool // no other properties
	exactly  bool
	item     int
	values   []any
	options  []int
	props    map[string]int
	needs    []string
	needsOne [][]string // at least one of these groups of properties
	names    bool       // the keys are identifiers
	fill     any        // the value of a missing argument
	not      int        // a rule that must not hold, or 0
}

// rulebook holds the rules of one catalog. The first one takes anything.
type rulebook struct {
	list       []rule
	common     map[string]int
	components map[string]int
	calls      map[string]int // the arguments of each function
	agentOnly  map[string]bool
	byHand     map[string]bool // only in an action of a person
	defs       *ordered
	root       *ordered
	refs       map[string]int
	wrong      string // why the catalog cannot be read
}

func (b *rulebook) add(r rule) int {
	if r.low == 0 && r.high == 0 {
		r.low, r.high = math.Inf(-1), math.Inf(1)
	}
	if r.above == 0 && r.below == 0 {
		r.above, r.below = math.Inf(-1), math.Inf(1)
	}
	b.list = append(b.list, r)
	return len(b.list) - 1
}

func texts(list ...string) rule {
	r := rule{kind: one}
	for _, w := range list {
		r.values = append(r.values, w)
	}
	return r
}

func newRulebook(root *ordered) *rulebook {
	b := &rulebook{common: map[string]int{}, components: map[string]int{}, calls: map[string]int{}, agentOnly: map[string]bool{}, byHand: map[string]bool{}, defs: root.obj("$defs"), root: root, refs: map[string]int{}}
	free := b.add(rule{})
	text, num, flag := b.add(rule{kind: word}), b.add(rule{kind: number}), b.add(rule{kind: boolean})
	open := b.add(rule{kind: record})
	binding := b.add(rule{kind: record, props: map[string]int{"path": text, "@path": text}, needsOne: [][]string{{"@path"}, {"path"}}})
	returns := b.add(texts("string", "number", "boolean", "array", "object", "any", "void"))
	call := b.add(rule{kind: record, closed: true, props: map[string]int{"call": text, "@call": text, "args": open, "returnType": returns, "catalogId": text}, needsOne: [][]string{{"@call"}, {"call"}}})
	literal := b.add(rule{kind: record, not: b.add(rule{kind: record, needsOne: [][]string{{"@path"}, {"path"}, {"@call"}, {"call"}}})})
	union := func(options ...int) int { return b.add(rule{kind: either, options: options}) }
	ids := b.add(rule{kind: array, item: text})
	template := b.add(rule{kind: record, props: map[string]int{"componentId": text, "path": text}, needs: []string{"componentId", "path"}})
	dynamicText, dynamicFlag, dynamicNumber := union(text, binding, call), union(flag, binding, call), union(num, binding, call)
	live := b.add(texts("off", "polite", "assertive"))
	about := b.add(rule{kind: record, props: map[string]int{"label": dynamicText, "description": dynamicText, "live": live, "hidden": dynamicFlag}})
	check := b.add(rule{kind: record, props: map[string]int{"condition": union(flag, binding, call), "message": text}, needs: []string{"condition"}})
	checks := b.add(rule{kind: array, item: check})
	event := b.add(rule{kind: record, closed: true, props: map[string]int{"name": text, "userMessage": dynamicText, "context": open}, needs: []string{"name"}})
	extensions := b.add(rule{kind: record, names: true})
	b.common = map[string]int{
		"ComponentId": text, "Child": text, "CallId": text, "DataBinding": binding, "FunctionCall": call,
		"DynamicString": dynamicText, "DynamicBoolean": dynamicFlag, "DynamicNumber": dynamicNumber,
		"DynamicStringList": union(ids, binding, call), "DynamicValue": union(text, num, flag, b.add(rule{kind: array, item: free}), binding, call, literal),
		"AccessibilityAttributes": about, "Extensions": extensions, "ChildList": union(ids, template), "CheckRule": check,
		"Checkable": b.add(rule{kind: record, props: map[string]int{"checks": checks, "@checks": checks}}),
		"Action": union(b.add(rule{kind: record, closed: true, props: map[string]int{"event": event}, needs: []string{"event"}}),
			b.add(rule{kind: record, closed: true, props: map[string]int{"functionCall": call}, needs: []string{"functionCall"}})),
		"@metadata": b.add(rule{kind: record, closed: true, props: map[string]int{"extensions": extensions}}), "@checks": checks,
		"@index": b.add(rule{kind: record, props: map[string]int{"offset": union(binding, call, b.add(rule{kind: numeric}))}}),
	}
	common := root.obj("$defs")
	allowed := func(union, prefix string) func(string) bool {
		list, has := common.obj(union).get("oneOf").([]any)
		names := map[string]bool{}
		for _, v := range list {
			o, _ := v.(*ordered)
			if name, ok := strings.CutPrefix(o.str("$ref"), prefix); ok {
				names[unescape(name)] = true
			}
		}
		return func(name string) bool { return !has || names[name] }
	}
	known := allowed("anyComponent", "#/components/")
	for _, name := range root.obj("components").keysOf() {
		if known(name) {
			b.components[name] = b.component(root.obj("components").obj(name))
		}
	}
	known = allowed("anyFunction", "#/functions/")
	for _, name := range root.obj("functions").keysOf() {
		if f := root.obj("functions").obj(name); f != nil && known(name) {
			b.calls[name] = b.arguments(f)
			b.agentOnly[name] = f.str("allowedCallers") == "agentOnly"
			b.byHand[name] = f.get("requiresUserActivation") == true
		}
	}
	return b
}

// messages holds the rule of each message, in the same form as the ones of a catalog.
var messages = func() *rulebook {
	b := newRulebook(nil)
	text, flag, open := b.common["ComponentId"], b.add(rule{kind: boolean}), b.add(rule{kind: record})
	component := b.add(rule{kind: record, props: map[string]int{"id": text, "component": text}, needs: []string{"component", "id"},
		not: b.add(rule{kind: record, props: map[string]int{"component": b.add(texts("Surface"))}, needs: []string{"component"}})})
	some := b.add(rule{kind: array, item: component, low: 1, high: math.Inf(1)})
	message := func(name string, props map[string]int, needs ...string) {
		props["surfaceId"] = text
		body := b.add(rule{kind: record, closed: true, props: props, needs: append(needs, "surfaceId")})
		b.calls[name] = b.add(rule{kind: record, closed: true, props: map[string]int{"version": text, name: body}})
	}
	message("createSurface", map[string]int{"catalogId": text, "sendDataModel": flag, "components": some, "dataModel": open, "metadata": b.common["@metadata"], "theme": 0})
	message("updateComponents", map[string]int{"components": some}, "components")
	message("updateDataModel", map[string]int{"path": text, "value": 0})
	message("deleteSurface", map[string]int{})
	return b
}()

// pointer says whether a path is a JSON Pointer.
func pointer(path string) bool {
	for i, c := range path {
		if c == '~' && !strings.HasPrefix(path[i+1:], "0") && !strings.HasPrefix(path[i+1:], "1") {
			return false
		}
	}
	return path == "" || path[0] == '/'
}

func unescape(t string) string {
	return strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
}

// at follows a reference inside of the catalog.
func (b *rulebook) at(ref string) *ordered {
	if !strings.HasPrefix(ref, "#/") {
		return nil
	}
	var v any = b.root
	for _, t := range strings.Split(ref[2:], "/") {
		switch x := v.(type) {
		case *ordered:
			v = x.get(unescape(t))
		case []any:
			i, ok := index(t)
			if !ok || i >= len(x) {
				return nil
			}
			v = x[i]
		}
	}
	o, _ := v.(*ordered)
	return o
}

// shared gives the rule of a type that every catalog may name.
func (b *rulebook) shared(ref string) (int, bool) {
	_, name, ok := strings.Cut(ref, "#/$defs/")
	if !ok {
		return 0, false
	}
	id, known := b.common[name]
	return id, known && !strings.HasPrefix(name, "@")
}

func words(l []any) []string {
	out := []string{}
	for _, v := range l {
		if s, ok := v.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

// schema reads one schema and gives the number of its rule.
func (b *rulebook) schema(s *ordered) int {
	if s == nil {
		return 0
	}
	if ref := s.str("$ref"); ref != "" {
		if id, ok := b.shared(ref); ok {
			return id
		}
		if strings.HasPrefix(ref, "#/") {
			if id, ok := b.refs[ref]; ok {
				return id
			}
			target := b.at(ref)
			id := b.add(rule{kind: never})
			b.refs[ref] = id
			if target != nil {
				b.list[id] = rule{kind: every, options: []int{b.schema(target)}}
			}
			return id
		}
	}
	for _, key := range []string{"oneOf", "anyOf"} {
		if options := objects(s.list(key)); len(options) > 0 {
			r := rule{kind: either, exactly: key == "oneOf"}
			for _, o := range options {
				r.options = append(r.options, b.schema(o))
			}
			return b.add(r)
		}
	}
	r := rule{}
	if c := s.get("const"); s.has("const") {
		r = rule{kind: one, values: []any{c}}
	} else if all := objects(s.list("allOf")); len(all) > 0 {
		r = b.all(s, all)
	} else if l := s.list("enum"); len(l) > 0 {
		r = rule{kind: one, values: l}
	} else {
		r = b.typed(s)
	}
	if not := s.obj("not"); not != nil {
		r.not = b.schema(not)
	}
	r.fill = plainJSON(s.get("default"))
	return b.add(r)
}

// plainJSON gives a value of a catalog without the order of its keys.
func plainJSON(v any) any {
	switch x := v.(type) {
	case []any:
		out := make([]any, len(x))
		for i, w := range x {
			out[i] = plainJSON(w)
		}
		return out
	case *ordered:
		out := make(object, len(x.keys))
		for k, w := range x.vals {
			out[k] = plainJSON(w)
		}
		return out
	}
	return v
}

func objects(l []any) []*ordered {
	out := []*ordered{}
	for _, v := range l {
		if o, ok := v.(*ordered); ok {
			out = append(out, o)
		}
	}
	return out
}

func (b *rulebook) typed(s *ordered) rule {
	limit := func(low, high string) (float64, float64) {
		l, h := math.Inf(-1), math.Inf(1)
		if v, ok := s.get(low).(float64); ok {
			l = v
		}
		if v, ok := s.get(high).(float64); ok {
			h = v
		}
		return l, h
	}
	for _, key := range []string{"pattern", "patternProperties", "multipleOf"} {
		if s.has(key) {
			b.wrong = "the schema keyword '" + key + "' is not supported"
		}
	}
	r := rule{}
	switch s.str("type") {
	case "string":
		r = rule{kind: word, uri: s.str("format") == "uri"}
		r.low, r.high = limit("minLength", "maxLength")
	case "integer", "number":
		r = rule{kind: number, whole: s.str("type") == "integer"}
		r.low, r.high = limit("minimum", "maximum")
		r.above, r.below = limit("exclusiveMinimum", "exclusiveMaximum")
	case "boolean":
		r = rule{kind: boolean}
	case "array":
		r = rule{kind: array, item: b.schema(s.obj("items")), unique: s.get("uniqueItems") == true}
		r.low, r.high = limit("minItems", "maxItems")
	case "object":
		r = rule{kind: record}
		if s.obj("properties") != nil {
			b.properties(&r, s)
			r.closed = shut(s)
			r.needs = needed(r, words(s.list("required")))
		}
	}
	return r
}

func shut(s *ordered) bool {
	return s.get("additionalProperties") == false || s.get("unevaluatedProperties") == false
}

func open(s *ordered) bool {
	for _, key := range []string{"additionalProperties", "unevaluatedProperties"} {
		if s.get(key) == true || s.obj(key) != nil {
			return true
		}
	}
	return false
}

func (b *rulebook) properties(r *rule, s *ordered) {
	if r.props == nil {
		r.props = map[string]int{}
	}
	for _, k := range s.obj("properties").keysOf() {
		r.props[k] = b.schema(s.obj("properties").obj(k))
	}
}

// needed keeps the required properties that are declared.
func needed(r rule, names []string) []string {
	out := []string{}
	for _, k := range names {
		if _, has := r.props[k]; has {
			out = append(out, k)
		}
	}
	sort.Strings(out)
	return out
}

// part is a piece of an object that several schemas make together: a schema, or the properties of a shared type.
type part struct {
	schema *ordered
	props  map[string]int
}

// parts gives the pieces in the order in which a later one counts: the shared types, the references, the inline schemas, the schema itself.
func (b *rulebook) parts(s *ordered, seen map[string]bool, at bool) []part {
	var mixins, local, inline []part
	for _, sub := range objects(s.list("allOf")) {
		ref := sub.str("$ref")
		switch {
		case ref == "":
			inline = append(inline, b.parts(sub, seen, at)...)
		case strings.HasPrefix(ref, "#/"):
			if target := b.at(ref); target != nil && !seen[ref] {
				seen[ref] = true
				local = append(local, b.parts(target, seen, at)...)
			}
		case strings.HasSuffix(ref, "/ComponentCommon"):
			mixins = append(mixins, part{props: map[string]int{"accessibility": b.common["AccessibilityAttributes"], "@accessibility": b.common["AccessibilityAttributes"], "@metadata": b.common["@metadata"]}})
		default:
			if id, ok := b.shared(ref); ok && b.list[id].kind == record && len(b.list[id].needsOne) == 0 {
				mixins = append(mixins, part{props: b.list[id].props})
			}
		}
	}
	if !at {
		for i, m := range mixins {
			mixins[i].props = map[string]int{}
			for k, id := range m.props {
				if !strings.HasPrefix(k, "@") {
					mixins[i].props[k] = id
				}
			}
		}
	}
	out := append(append(mixins, local...), inline...)
	if s.obj("properties") != nil {
		out = append(out, part{schema: s})
	}
	return out
}

func (b *rulebook) join(parts []part) rule {
	r := rule{kind: record, props: map[string]int{}}
	names := []string{}
	for _, p := range parts {
		if p.schema == nil {
			for k, id := range p.props {
				r.props[k] = id
			}
			continue
		}
		b.properties(&r, p.schema)
		names = append(names, words(p.schema.list("required"))...)
	}
	r.needs = names
	return r
}

func (b *rulebook) all(s *ordered, all []*ordered) rule {
	parts := b.parts(s, map[string]bool{}, false)
	if len(parts) == 0 {
		r := rule{kind: every}
		for _, o := range all {
			r.options = append(r.options, b.schema(o))
		}
		return r
	}
	r := b.join(parts)
	r.closed = shut(s)
	for _, p := range parts {
		r.closed = r.closed || p.schema != nil && shut(p.schema)
	}
	r.needs = needed(r, append(r.needs, words(s.list("required"))...))
	return r
}

func (b *rulebook) component(s *ordered) int {
	r := b.join(b.parts(s, map[string]bool{}, true))
	for _, k := range []string{"id", "component", "@catalogId"} {
		delete(r.props, k)
	}
	r.needs, r.closed = needed(r, r.needs), !open(s)
	return b.add(r)
}

// arguments gives the rule of the arguments of a function.
func (b *rulebook) arguments(f *ordered) int {
	args := f.obj("properties").obj("args")
	for _, sub := range objects(f.list("allOf")) {
		if own := sub.obj("properties").obj("args"); own != nil && f.obj("properties").obj("args") == nil {
			args = own
		}
	}
	if args == nil {
		return b.add(rule{kind: record})
	}
	r, loose := rule{kind: record, props: map[string]int{}}, open(args)
	names, seen := []string{}, map[string]bool{}
	var collect func(s *ordered)
	collect = func(s *ordered) {
		if ref := s.str("$ref"); ref != "" {
			if target := b.at(ref); target == nil {
				loose = true
			} else if !seen[ref] {
				seen[ref] = true
				collect(target)
			}
		}
		for _, sub := range objects(s.list("allOf")) {
			collect(sub)
		}
		groups := [][]string{}
		for _, o := range objects(s.list("anyOf")) {
			if l := words(o.list("required")); len(l) > 0 && len(o.keysOf()) == 1 {
				groups = append(groups, l)
			}
		}
		if n := len(s.list("anyOf")); n > 0 && n == len(groups) {
			r.needsOne = groups
		} else {
			loose = loose || n > 0
		}
		loose = loose || s.has("oneOf") || open(s)
		b.properties(&r, s)
		names = append(names, words(s.list("required"))...)
	}
	collect(args)
	r.needs, r.closed = needed(r, names), !loose
	return b.add(r)
}

// breaks says how a value breaks a rule, or nothing.
func (b *rulebook) breaks(id int, v any, at string) string {
	r := &b.list[id]
	if r.not != 0 && b.breaks(r.not, v, at) == "" {
		return where(at) + " is not allowed"
	}
	size := func(n int) bool { return float64(n) < r.low || float64(n) > r.high }
	switch r.kind {
	case never:
		return where(at) + " has a type that its catalog does not hold"
	case word:
		s, ok := v.(string)
		if !ok {
			return where(at) + " is no text" + got(v)
		}
		if size(len(utf16.Encode([]rune(s)))) {
			return where(at) + " has a wrong length"
		}
		if t := strings.TrimFunc(s, blank); r.uri && (t == "" || strings.ContainsFunc(t, blank)) {
			return where(at) + " is no address"
		}
	case number:
		n, ok := v.(float64)
		if !ok {
			return where(at) + " is no number" + got(v)
		}
		if n < r.low || n > r.high || n <= r.above || n >= r.below || r.whole && n != math.Trunc(n) {
			return where(at) + " is out of range"
		}
	case numeric:
		if _, ok := toNumber(v); !ok {
			return where(at) + " is no number" + got(v)
		}
	case boolean:
		if _, ok := v.(bool); !ok {
			return where(at) + " is neither true nor false" + got(v)
		}
	case array:
		l, ok := v.([]any)
		if !ok {
			return where(at) + " is no list" + got(v)
		}
		seen := map[string]bool{}
		for i, w := range l {
			if why := b.breaks(r.item, w, fmt.Sprint(at, "/", i)); why != "" {
				return why
			}
			if r.unique {
				seen[string(Canonical(w))] = true
			}
		}
		if size(len(l)) || r.unique && len(seen) != len(l) {
			return where(at) + " has a wrong number of items"
		}
	case record:
		o, ok := v.(object)
		if !ok {
			return where(at) + " is no object" + got(v)
		}
		return b.object(r, o, at)
	case one:
		for _, w := range r.values {
			if v == nil && w == nil || v != nil && scalar(v) && v == w {
				return ""
			}
		}
		return where(at) + " is none of the allowed values"
	case either:
		n := 0
		for _, o := range r.options {
			if b.breaks(o, v, at) == "" {
				n++
			}
		}
		if n == 0 || r.exactly && n > 1 {
			return where(at) + " has a wrong type" + got(v)
		}
	case every:
		for _, o := range r.options {
			if why := b.breaks(o, v, at); why != "" {
				return why
			}
		}
	}
	return ""
}

// ready gives the arguments that a function gets: nothing is missing that its schema fills in, and a boolean is one.
func (b *rulebook) ready(id int, v any) any {
	r := &b.list[id]
	for r.kind == every && len(r.options) == 1 {
		id = r.options[0]
		r = &b.list[id]
	}
	if id == b.common["DynamicBoolean"] {
		return truth(v)
	}
	switch x := v.(type) {
	case []any:
		if r.kind == array {
			out := make([]any, len(x))
			for i, w := range x {
				out[i] = b.ready(r.item, w)
			}
			return out
		}
	case object:
		if r.kind == record {
			out := make(object, len(x))
			for k, w := range x {
				if at, known := r.props[k]; known {
					w = b.ready(at, w)
				}
				if w != nil {
					out[k] = w
				}
			}
			for k, at := range r.props {
				if fill := b.list[at].fill; out[k] == nil && fill != nil {
					out[k] = fill
				}
			}
			return out
		}
	}
	return v
}

func (b *rulebook) object(r *rule, o object, at string) string {
	for _, k := range sorted(o) {
		id, known := r.props[k]
		if r.names && !identifier(k) {
			return where(at+"/"+k) + " is no identifier"
		}
		if !known && r.closed {
			return where(at+"/"+k) + " is not known"
		}
		if known {
			if why := b.breaks(id, o[k], at+"/"+k); why != "" {
				return why
			}
		}
	}
	for _, k := range r.needs {
		if _, has := o[k]; !has {
			return where(at+"/"+k) + " is missing"
		}
	}
	for _, group := range r.needsOne {
		all := true
		for _, k := range group {
			_, has := o[k]
			all = all && has
		}
		if all {
			return ""
		}
	}
	if len(r.needsOne) > 0 {
		return where(at) + " misses a property"
	}
	return ""
}

// toNumber turns a value into a number as ECMAScript does, or says that it is none.
func toNumber(v any) (float64, bool) {
	switch x := v.(type) {
	case nil:
		return 0, true
	case bool:
		if x {
			return 1, true
		}
		return 0, true
	case float64:
		return x, true
	case string:
		t := strings.TrimFunc(x, blank)
		if t == "" {
			return 0, true
		}
		if strings.Trim(t, "0123456789+-.eE") != "" {
			return 0, false
		}
		n, err := strconv.ParseFloat(t, 64)
		return n, err == nil || math.IsInf(n, 0)
	case []any:
		if len(x) == 0 {
			return 0, true
		}
		if _, flag := x[0].(bool); len(x) == 1 && !flag {
			return toNumber(x[0])
		}
	}
	return 0, false
}

func scalar(v any) bool {
	switch v.(type) {
	case []any, object:
		return false
	}
	return true
}

// got names the kind of a value that breaks a rule.
func got(v any) string {
	switch v.(type) {
	case nil:
		return ", it is null"
	case bool:
		return ", it is a boolean"
	case float64:
		return ", it is a number"
	case string:
		return ", it is a text"
	case []any:
		return ", it is a list"
	}
	return ", it is an object"
}

func where(at string) string {
	if at == "" {
		return "it"
	}
	return "'" + at + "'"
}

// blank is the space of ECMAScript.
func blank(r rune) bool { return r == 0xfeff || r != 0x85 && unicode.IsSpace(r) }

func within(ranges [][2]rune, c rune) bool {
	i := sort.Search(len(ranges), func(i int) bool { return ranges[i][1] >= c })
	return i < len(ranges) && ranges[i][0] <= c
}

// identifier says whether a name is one of UAX #31.
func identifier(name string) bool {
	for i, c := range name {
		if ranges := xidMore; !within(ranges, c) && (i > 0 || c != '_') || i == 0 && c != '_' && !within(xidStart, c) {
			return false
		}
	}
	return name != ""
}

const maxArgs = 1000 // the arguments of a call, as in the official core

// checker checks one component before it changes anything.
type checker struct {
	core   *Core
	home   *Catalog // the catalog of the surface
	own    *Catalog // the catalog of the component
	beyond bool     // check the calls of other catalogs
}

func invalid(message string) *Error { return fail("VALIDATION_FAILED", message) }

// component checks a component against its catalog.
func (c *checker) component(id, kind string, o object) *Error {
	if !identifier(id) {
		return invalid("the id '" + id + "' is no identifier")
	}
	if !identifier(kind) {
		return invalid("the type '" + kind + "' is no identifier")
	}
	b, props := c.own.rules, make(object, len(o))
	r, known := b.components[kind]
	for k, v := range o {
		if k != "id" && k != "component" && k != "@catalogId" {
			props[k] = v
		}
	}
	for _, m := range []struct{ key, rule string }{{"@metadata", "@metadata"}, {"@accessibility", "AccessibilityAttributes"}, {"@checks", "@checks"}} {
		v, has := props[m.key]
		if !has {
			continue
		}
		_, declared := b.list[r].props[m.key]
		if m.key == "@checks" && known && !declared {
			return invalid("component '" + id + "': it takes no checks")
		}
		if why := b.breaks(b.common[m.rule], v, "/"+m.key); why != "" && (known || m.key != "@checks") {
			return invalid("component '" + id + "': " + why)
		}
		if !declared {
			delete(props, m.key)
		}
	}
	if known {
		if why := b.breaks(r, props, ""); why != "" {
			return invalid("component '" + id + "': " + why)
		}
	}
	for _, c.beyond = range []bool{false, true} {
		for _, k := range sorted(o) {
			if k == "id" || k == "component" || k == "@metadata" || k == "@catalogId" {
				continue
			}
			if reserved(k) && k != "@accessibility" && k != "@checks" {
				return invalid("component '" + id + "': '" + k + "' is reserved by the protocol")
			}
			if err := c.calls(o[k]); err != nil {
				err.Message = "component '" + id + "': " + err.Message
				return err
			}
		}
	}
	return nil
}

// reserved says whether a key belongs to the protocol.
func reserved(k string) bool {
	return strings.HasPrefix(k, "@") && !strings.HasPrefix(k, "@@") && k != "@path" && k != "@call"
}

// calls checks the function calls in a value.
func (c *checker) calls(v any) *Error {
	switch x := v.(type) {
	case []any:
		for _, w := range x {
			if err := c.calls(w); err != nil {
				return err
			}
		}
	case object:
		keys := sorted(x)
		for _, k := range keys {
			if reserved(k) {
				return invalid("'" + k + "' is reserved by the protocol")
			}
		}
		if name, ok := x["@call"].(string); ok {
			if err := c.call(name, x); err != nil {
				return err
			}
		}
		for _, k := range keys {
			if err := c.calls(x[k]); err != nil {
				return err
			}
		}
	}
	return nil
}

func (c *checker) call(name string, call object) *Error {
	id, named := call["catalogId"]
	catalog, system := c.home, strings.HasPrefix(name, "@")
	if text, ok := id.(string); ok {
		catalog = c.core.catalogs[text]
	} else if named {
		return invalid("the call of '" + name + "' names no catalog")
	}
	if system && named {
		return invalid("the function '" + name + "' belongs to no catalog")
	}
	if c.beyond {
		if system || catalog == c.own {
			return nil
		}
		if catalog == nil {
			return fail("CATALOG_NOT_FOUND", "the catalog of the function '"+name+"' is not known")
		}
	}
	given, has := call["args"]
	args, ok := given.(object)
	if has && given != nil && !ok {
		return invalid("the arguments of '" + name + "' are no object")
	}
	if !identifier(strings.TrimPrefix(name, "@")) {
		return invalid("the function '" + name + "' is no identifier")
	}
	if len(args) > maxArgs {
		return invalid("the function '" + name + "' has too many arguments")
	}
	for _, k := range sorted(args) {
		if !identifier(k) {
			return invalid("the argument '" + k + "' is no identifier")
		}
	}
	if name == "@index" {
		return c.arguments(c.own.rules, c.own.rules.common["@index"], name, args)
	}
	if system || !c.beyond && catalog != c.own {
		return nil
	}
	if catalog.rules.agentOnly[name] {
		return invalid("the function '" + name + "' is only for the agent")
	}
	if r, known := catalog.rules.calls[name]; known {
		return c.arguments(catalog.rules, r, name, args)
	}
	return nil
}

func (c *checker) arguments(b *rulebook, r int, name string, args object) *Error {
	if args == nil {
		args = object{}
	}
	if why := b.breaks(r, args, "/args"); why != "" {
		return invalid("the function '" + name + "': " + why)
	}
	return nil
}
