package a2ui

import (
	"sort"
	"strconv"
	"strings"
)

// A value is what JSON holds: nil, bool, float64, string, []any or map[string]any. A value that is missing and null are one.
// Values are never changed in place: the data model replaces each container on the way to a change, so a node may keep what it read.

type object = map[string]any

func equal(a, b any) bool {
	switch x := a.(type) {
	case []any:
		y, ok := b.([]any)
		if !ok || len(x) != len(y) {
			return false
		}
		if len(x) == 0 || &x[0] == &y[0] {
			return true
		}
		for i := range x {
			if !equal(x[i], y[i]) {
				return false
			}
		}
		return true
	case object:
		y, ok := b.(object)
		if !ok {
			return false
		}
		for k, v := range x {
			if !equal(v, y[k]) {
				return false
			}
		}
		for k, w := range y {
			if w != nil && x[k] == nil {
				return false
			}
		}
		return true
	case Binding:
		y, ok := b.(Binding)
		return ok && x.Writable == y.Writable && x.Path == y.Path && equal(x.Value, y.Value)
	}
	switch b.(type) {
	case []any, object, Binding:
		return false
	}
	return a == b
}

// truth is the DynamicBoolean coercion of the protocol.
func truth(v any) bool {
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(x, "true")
	case float64:
		return x != 0 && x == x
	case object:
		valid, _ := x["valid"].(bool)
		return valid
	}
	return false
}

func tokens(path string) ([]string, error) {
	out := strings.FieldsFunc(path, func(r rune) bool { return r == '/' })
	for i, t := range out {
		if strings.Contains(t, "~") {
			t = strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
			out[i] = t
		}
		if t == "__proto__" || t == "constructor" || t == "prototype" {
			return nil, fail("DATA_ERROR", "forbidden path segment '"+t+"' in '"+path+"'")
		}
	}
	return out, nil
}

const maxIndex = 10000

// index reads an array index as JSON Pointer writes it: no sign and no leading zero.
func index(t string) (int, bool) {
	if t == "" || (len(t) > 1 && t[0] == '0') {
		return 0, false
	}
	for _, c := range t {
		if c < '0' || c > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(t)
	return n, err == nil
}

func read(root any, path string) any {
	ts, err := tokens(path)
	if err != nil {
		return nil
	}
	for _, t := range ts {
		switch x := root.(type) {
		case object:
			root = x[t]
		case []any:
			i, ok := index(t)
			if !ok || i >= len(x) {
				return nil
			}
			root = x[i]
		default:
			return nil
		}
	}
	return root
}

// write gives the data with v at the path; null removes a key and empties an array slot.
func write(root any, path string, v any) (any, error) {
	ts, err := tokens(path)
	if err != nil {
		return nil, err
	}
	if len(ts) == 0 {
		if v == nil {
			v = object{}
		}
		return v, nil
	}
	if v == nil && read(root, path) == nil {
		return root, nil
	}
	return put(root, ts, v, path)
}

func put(at any, ts []string, v any, path string) (any, error) {
	if len(ts) == 0 {
		return v, nil
	}
	if at == nil {
		if _, ok := index(ts[0]); ok {
			at = []any{}
		} else {
			at = object{}
		}
	}
	switch x := at.(type) {
	case object:
		next, err := put(x[ts[0]], ts[1:], v, path)
		if err != nil {
			return nil, err
		}
		out := make(object, len(x)+1)
		for k, w := range x {
			out[k] = w
		}
		if next == nil && len(ts) == 1 {
			delete(out, ts[0])
		} else {
			out[ts[0]] = next
		}
		return out, nil
	case []any:
		i, ok := index(ts[0])
		if !ok || i > maxIndex {
			return nil, fail("DATA_ERROR", "'"+ts[0]+"' is no array index in '"+path+"'")
		}
		var old any
		if i < len(x) {
			old = x[i]
		}
		next, err := put(old, ts[1:], v, path)
		if err != nil {
			return nil, err
		}
		out := make([]any, max(len(x), i+1))
		copy(out, x)
		out[i] = next
		return out, nil
	}
	return nil, fail("DATA_ERROR", "'"+path+"' goes through a value that holds nothing")
}

// join gives the absolute path of one that a component at base names.
func join(base, path string) string {
	if strings.HasPrefix(path, "/") {
		return path
	}
	if strings.HasSuffix(base, "/") {
		return base + path
	}
	return base + "/" + path
}

// sorted gives the keys of an object in one order, so that the same input always runs, fails and numbers in the same way.
func sorted(o object) []string {
	keys := make([]string, 0, len(o))
	for k := range o {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
