package document

import (
	"encoding/json"
	"os"
	"reflect"
	"testing"
)

func TestExplicitTemplateChangesMatchArchivedPureTransform(t *testing.T) {
	raw, err := os.ReadFile("testdata/python-binding.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name                      string
		Document, Request, Target json.RawMessage
		Valid                     bool
		Expected                  struct {
			Document json.RawMessage
			Changes  []string
			Affected []string `json:"affected_slides"`
			Issues   json.RawMessage
		}
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range cases {
		t.Run(fixture.Name, func(t *testing.T) {
			doc, err := Normalize(fixture.Document)
			if err != nil {
				t.Fatal(err)
			}
			original, _ := doc.JSON()
			request, err := ParseTemplateChange(fixture.Request, false)
			if err != nil {
				t.Fatal(err)
			}
			target, err := decode(fixture.Target)
			if err != nil {
				t.Fatal(err)
			}
			result, err := doc.ChangeTemplate(request, target)
			if !fixture.Valid {
				if err == nil {
					t.Fatal("unsafe mapping accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			actual, _ := result.Document.JSON()
			var a, b any
			json.Unmarshal(actual, &a)
			json.Unmarshal(fixture.Expected.Document, &b)
			if !reflect.DeepEqual(a, b) {
				t.Fatal("saved document differs from archived explicit transform")
			}
			if !reflect.DeepEqual(result.Changes, fixture.Expected.Changes) || !reflect.DeepEqual(result.Affected, fixture.Expected.Affected) {
				t.Fatal("preview changes differ", result.Changes, fixture.Expected.Changes, result.Affected, fixture.Expected.Affected)
			}
			diagnostics, _ := json.Marshal(result.Issues)
			json.Unmarshal(diagnostics, &a)
			json.Unmarshal(fixture.Expected.Issues, &b)
			if !reflect.DeepEqual(a, b) {
				t.Fatal("preview diagnostics differ", string(diagnostics), string(fixture.Expected.Issues))
			}
			unchanged, _ := doc.JSON()
			if string(original) != string(unchanged) {
				t.Fatal("preview mutated saved document")
			}
		})
	}
}
