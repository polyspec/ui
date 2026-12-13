package a2ui

import (
	"fmt"
	"os"
	"strings"
	"testing"
)

// No depth ends the program.
func TestDeep(t *testing.T) {
	data, err := os.ReadFile("../../contracts/a2ui/basic_catalog.json")
	if err != nil {
		t.Fatal(err)
	}
	catalog, err := ParseCatalog(data)
	if err != nil {
		t.Fatal(err)
	}
	c := New()
	c.AddCatalog(catalog)
	list := []any{}
	for i := range 3000 {
		id := fmt.Sprint("c", i)
		if i == 0 {
			id = "root"
		}
		list = append(list, object{"id": id, "component": "Column", "children": []any{fmt.Sprint("c", i+1)}})
	}
	u := c.Receive(object{"version": "1.0", "createSurface": object{"surfaceId": "s", "catalogId": catalog.ID, "components": list}})
	if len(u.Errors) != 0 || len(u.Changes) != 3001 { // the last one waits for its component
		t.Fatal(u.Errors, len(u.Changes))
	}
	const deep = 20000
	var value any = 1.0
	for range deep {
		value = []any{value}
	}
	for _, v := range []any{value, 1.0, nil} {
		u := c.Receive(object{"version": "1.0", "updateDataModel": object{"surfaceId": "s", "path": strings.Repeat("/a", deep), "value": v}})
		if len(u.Errors) != 0 {
			t.Fatal(u.Errors[0].Code)
		}
	}
}
