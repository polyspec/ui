package a2ui

import (
	"fmt"
	"os"
	"testing"
)

// rows gives a surface that shows one row of two components for each of n values.
func rows(b *testing.B, n int) (*Core, *Surface) {
	data, err := os.ReadFile("../../contracts/a2ui/basic_catalog.json")
	if err != nil {
		b.Fatal(err)
	}
	catalog, err := ParseCatalog(data)
	if err != nil {
		b.Fatal(err)
	}
	c := New()
	c.AddCatalog(catalog)
	list := make([]any, n)
	for i := range list {
		list[i] = map[string]any{"name": fmt.Sprint("row ", i), "note": "n"}
	}
	path := func(p string) any { return map[string]any{"@path": p} }
	u := c.Receive(map[string]any{"version": "1.0", "createSurface": map[string]any{"surfaceId": "s", "catalogId": catalog.ID,
		"dataModel": map[string]any{"list": list}, "components": []any{
			map[string]any{"id": "root", "component": "Column", "children": map[string]any{"componentId": "row", "path": "/list"}},
			map[string]any{"id": "row", "component": "Row", "children": []any{"name", "note"}},
			map[string]any{"id": "name", "component": "Text", "text": path("name")},
			map[string]any{"id": "note", "component": "Text", "text": path("note")},
		}}})
	if len(u.Errors) > 0 || len(u.Changes) != 3*n+1 {
		b.Fatal(u.Errors, len(u.Changes))
	}
	return c, c.Surface("s")
}

func BenchmarkOneValueOf1000Rows(b *testing.B) {
	c, _ := rows(b, 1000)
	b.ReportAllocs()
	for i := 0; b.Loop(); i++ {
		u := c.Receive(map[string]any{"version": "1.0", "updateDataModel": map[string]any{"surfaceId": "s", "path": "/list/500/name", "value": fmt.Sprint(i)}})
		if len(u.Changes) != 1 {
			b.Fatal(len(u.Changes))
		}
	}
}

func BenchmarkOpen1000Rows(b *testing.B) {
	for b.Loop() {
		rows(b, 1000)
	}
}
