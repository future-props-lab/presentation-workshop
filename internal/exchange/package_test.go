package exchange

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"os"
	"reflect"
	"testing"

	"github.com/future-props-lab/presentation-workshop/internal/document"
)

const simpleDocument = `{"version":3,"width":1280,"height":720,"slides":[{"id":"page","background":"#FFFFFF","notes":"Private synthetic note","elements":[]}]}`

func TestNativePackageRetainsEditableDocumentAndOriginalAssets(t *testing.T) {
	doc, err := document.Normalize([]byte(simpleDocument))
	if err != nil {
		t.Fatal(err)
	}
	svg := []byte(`<svg xmlns="http://www.w3.org/2000/svg" width="40" height="40"><rect width="40" height="40" fill="#000000"/></svg>`)
	assets := map[string]File{"original": {Filename: "source.svg", MIME: "image/svg+xml", Content: svg}}
	raw, err := Package("Synthetic", doc, assets)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Package("Synthetic", doc, assets)
	if err != nil || !bytes.Equal(raw, second) {
		t.Fatal("pinned package is unstable", err)
	}
	parsed, err := Native("test.fplppt", raw)
	if err != nil {
		t.Fatal(err)
	}
	var before, after any
	rawDoc, _ := doc.JSON()
	json.Unmarshal(rawDoc, &before)
	json.Unmarshal(parsed.Document, &after)
	if !reflect.DeepEqual(before, after) || parsed.Title != "Synthetic" || len(parsed.SourceSHA) != 64 || len(parsed.Assets) != 1 {
		t.Fatal("package lost native structure or references")
	}
}
func TestArchiveRejectsUnsafePathsDuplicateEntriesSymlinksAndExpandedLimit(t *testing.T) {
	for _, name := range []string{"../outside", "/absolute", "assets/../../outside", `assets\outside`, "duplicate", "symlink", "oversize"} {
		t.Run(name, func(t *testing.T) {
			output := &bytes.Buffer{}
			writer := zip.NewWriter(output)
			header := &zip.FileHeader{Name: name, Method: zip.Store}
			if name == "symlink" {
				header.SetMode(os.ModeSymlink | 0600)
			}
			if name == "oversize" {
				header.UncompressedSize64 = MaxBytes + 1
				file, err := writer.CreateRaw(header)
				if err != nil {
					t.Fatal(err)
				}
				file.Write([]byte("x"))
			} else {
				file, _ := writer.CreateHeader(header)
				file.Write([]byte("x"))
			}
			if name == "duplicate" {
				file, _ := writer.Create(name)
				file.Write([]byte("y"))
			}
			writer.Close()
			if _, err := CheckedArchive(output.Bytes()); err == nil {
				t.Fatal("unsafe archive accepted")
			}
		})
	}
}
func TestNativeJSONUsesProviderValidationAndUpgradesLegacy(t *testing.T) {
	parsed, err := Native("legacy.json", []byte(`{"title":"Legacy","document":{"version":2,"width":1280,"height":720,"slides":[{"id":"page","background":"#FFFFFF","notes":"","elements":[]}]}}`))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	json.Unmarshal(parsed.Document, &doc)
	if doc["version"] != float64(3) {
		t.Fatal("legacy version not upgraded")
	}
	if _, err := Native("bad.json", []byte(`{"title":"","document":{}}`)); err == nil {
		t.Fatal("invalid project accepted")
	}
}
