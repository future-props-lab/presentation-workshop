package document

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestRenderExpansionAndEditableMaterializationMatchPython(t *testing.T) {
	raw, err := os.ReadFile("testdata/python-resolver.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name         string          `json:"name"`
		Input        json.RawMessage `json:"input"`
		Resolved     json.RawMessage `json:"resolved"`
		Materialized json.RawMessage `json:"materialized"`
		Issues       json.RawMessage `json:"issues"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	equal := func(t *testing.T, label string, actual, expected []byte) {
		t.Helper()
		var a, b any
		if json.Unmarshal(actual, &a) != nil || json.Unmarshal(expected, &b) != nil {
			t.Fatal("invalid oracle JSON")
		}
		if !reflect.DeepEqual(a, b) {
			t.Fatal(label + " differs from provider render contract")
		}
	}
	for _, fixture := range cases {
		t.Run(fixture.Name, func(t *testing.T) {
			doc, err := Normalize(fixture.Input)
			if err != nil {
				t.Fatal(err)
			}
			original, _ := doc.JSON()
			resolved, issues, err := doc.Resolve()
			if err != nil {
				t.Fatal(err)
			}
			rendered, _ := resolved.JSON()
			equal(t, "expanded scene", rendered, fixture.Resolved)
			diagnostics, _ := json.Marshal(issues)
			equal(t, "diagnostics", diagnostics, fixture.Issues)
			editable, err := doc.Materialize()
			if err != nil {
				t.Fatal(err)
			}
			materialized, _ := editable.JSON()
			equal(t, "editable scene", materialized, fixture.Materialized)
			after, _ := doc.JSON()
			if string(original) != string(after) {
				t.Fatal("saved document mutated during rendering")
			}
		})
	}
}
