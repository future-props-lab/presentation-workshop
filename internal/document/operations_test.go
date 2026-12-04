package document

import (
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
)

func TestNativeSceneOperationsMatchArchivedPythonOracle(t *testing.T) {
	raw, err := os.ReadFile("testdata/python-operations.json")
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name            string          `json:"name"`
		Document        json.RawMessage `json:"document"`
		Batch           json.RawMessage `json:"batch"`
		Expected        json.RawMessage `json:"expected"`
		Valid           bool            `json:"valid"`
		Fingerprint     string          `json:"fingerprint"`
		NormalizedBatch json.RawMessage `json:"normalized_batch"`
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
			before, _ := doc.JSON()
			batch, err := ParseBatch(fixture.Batch)
			if err != nil {
				t.Fatal(err)
			}
			fingerprint, err := batch.Fingerprint()
			if err != nil || fingerprint != fixture.Fingerprint {
				wanted, _ := decode(fixture.NormalizedBatch)
				actualRaw, _ := json.Marshal(batch.canonical)
				actual, _ := decode(actualRaw)
				t.Log(numberForms(wanted, actual, ""))
				t.Fatal("operation fingerprint differs from archived provider", fingerprint, err)
			}
			result, err := doc.Apply(batch)
			if (err == nil) != fixture.Valid {
				t.Fatalf("valid=%v: %v", fixture.Valid, err)
			}
			original, _ := doc.JSON()
			if string(original) != string(before) {
				t.Fatal("source changed")
			}
			if err != nil {
				return
			}
			received, _ := result.JSON()
			var actual, expected any
			json.Unmarshal(received, &actual)
			json.Unmarshal(fixture.Expected, &expected)
			if !reflect.DeepEqual(actual, expected) {
				t.Fatal("scene edit or route rebasing differs from provider contract")
			}
		})
	}
}
func numberForms(wanted, actual any, path string) []string {
	result := []string{}
	switch wanted := wanted.(type) {
	case map[string]any:
		actual := object(actual)
		for key, value := range wanted {
			result = append(result, numberForms(value, actual[key], path+"/"+key)...)
		}
	case []any:
		actual := list(actual)
		for i, value := range wanted {
			if i < len(actual) {
				result = append(result, numberForms(value, actual[i], fmt.Sprintf("%s/%d", path, i))...)
			}
		}
	case json.Number:
		if current, ok := actual.(json.Number); ok && current.String() != wanted.String() {
			result = append(result, fmt.Sprintf("%s: expected %s, received %s", path, wanted, current))
		}
	}
	return result
}
