package document

import (
	"encoding/json"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestNativeDocumentSemanticsMatchArchivedPythonFixtures(t *testing.T) {
	raw, err := os.ReadFile("testdata/python-documents.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name          string          `json:"name"`
		Input         json.RawMessage `json:"input"`
		Expected      json.RawMessage `json:"expected"`
		Valid         bool            `json:"valid"`
		SourceVersion int             `json:"source_version"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, fixture := range cases {
		t.Run(fixture.Name, func(t *testing.T) {
			value, err := Normalize(fixture.Input)
			if (err == nil) != fixture.Valid {
				t.Fatalf("valid=%v: %v", fixture.Valid, err)
			}
			if err != nil {
				return
			}
			if value.SourceVersion != fixture.SourceVersion {
				t.Fatal("legacy version lost")
			}
			received, err := value.JSON()
			if err != nil {
				t.Fatal(err)
			}
			var actual, expected any
			json.Unmarshal(received, &actual)
			json.Unmarshal(fixture.Expected, &expected)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatal("normalized native document differs from provider contract")
			}
			again, err := Normalize(received)
			if err != nil {
				t.Fatal("normalized document not readable", err)
			}
			second, _ := again.JSON()
			if string(received) != string(second) {
				t.Fatal("normalization unstable")
			}
		})
	}
}
func TestLegacyEscapedUnicodeDoesNotCountAsLostDocumentCapacity(t *testing.T) {
	runs := []any{}
	for range 80 {
		runs = append(runs, Object{"text": strings.Repeat("中", 20000), "font": "Arial", "size": 20, "color": "#000000", "bold": false, "italic": false, "underline": false})
	}
	element := Object{"id": "text", "kind": "text", "x": 0, "y": 0, "width": 100, "height": 100, "rotation": 0, "locked": false, "fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 0, "paragraphs": []any{Object{"runs": runs, "align": "left", "line_height": 1.2, "bullet": false}}, "asset_id": nil, "crop": Object{"left": 0, "right": 0, "top": 0, "bottom": 0}}
	value := Object{"version": 3, "width": 1280, "height": 720, "slides": []any{Object{"id": "slide", "background": "#FFFFFF", "notes": "", "elements": []any{element}}}}
	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	escaped := []byte(strings.ReplaceAll(string(raw), "中", `\u4e2d`))
	if len(escaped) <= 8<<20 {
		t.Fatal("fixture did not exercise legacy escaped storage")
	}
	doc, err := Normalize(escaped)
	if err != nil {
		t.Fatal("valid legacy UTF-8 document capacity was reduced", err)
	}
	encoded, err := doc.JSON()
	if err != nil || len(encoded) > 8<<20 {
		t.Fatal("document did not return bounded native UTF-8", len(encoded), err)
	}
}
