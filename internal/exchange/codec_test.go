package exchange

import (
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/future-props-lab/presentation-workshop/internal/document"
)

func TestIsolatedPowerPointCodecRetainsNativeObjectsAndNotes(t *testing.T) {
	python, script := os.Getenv("FPL_TEST_PRESENTATION_ENGINE_PYTHON"), os.Getenv("FPL_TEST_PRESENTATION_ENGINE_SCRIPT")
	if python == "" || script == "" {
		t.Skip("explicit standalone codec test configuration required")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	os.Chmod(root, 0700)
	codec := NewCodec(python, script, root)
	doc, err := document.Normalize([]byte(`{"version":3,"width":1280,"height":720,"slides":[{"id":"page","background":"#FFFFFF","notes":"Synthetic editable notes","elements":[{"id":"native-text","kind":"text","x":100,"y":200,"width":400,"height":80,"rotation":0,"locked":false,"fill":"#FFFFFF","stroke":"#000000","stroke_width":0,"paragraphs":[{"runs":[{"text":"Editable text","font":"Arial","size":30,"color":"#000000","bold":false,"italic":false,"underline":false}],"align":"left","line_height":1.2,"bullet":false}],"asset_id":null,"crop":{"left":0,"right":0,"top":0,"bottom":0}},{"id":"native-shape","kind":"rect","x":600,"y":200,"width":200,"height":100,"rotation":15,"locked":false,"fill":"#FF0000","stroke":"#000000","stroke_width":1,"paragraphs":[],"asset_id":null,"crop":{"left":0,"right":0,"top":0,"bottom":0}}]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := codec.Encode(context.Background(), doc, map[string]File{})
	if err != nil {
		t.Fatal(err)
	}
	files, err := CheckedArchive(raw)
	if err != nil {
		t.Fatal(err)
	}
	slide, err := readEntry(files, "ppt/slides/slide1.xml")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(slide), "Editable text") || strings.Count(string(slide), "<p:sp>") != 2 || strings.Contains(string(slide), "<p:pic>") {
		t.Fatal("native objects were flattened")
	}
	notes, err := readEntry(files, "ppt/notesSlides/notesSlide1.xml")
	if err != nil || !strings.Contains(string(notes), "Synthetic editable notes") {
		t.Fatal("notes lost", err)
	}
	parsed, err := codec.Decode(context.Background(), "roundtrip.pptx", raw)
	if err != nil {
		t.Fatal(err)
	}
	var decoded map[string]any
	json.Unmarshal(parsed.Document, &decoded)
	pages := decoded["slides"].([]any)
	page := pages[0].(map[string]any)
	if len(pages) != 1 || len(page["elements"].([]any)) != 2 || page["notes"] != "Synthetic editable notes" {
		t.Fatal("round trip lost native objects or notes")
	}
	entries, err := os.ReadDir(root)
	if err != nil || len(entries) != 0 {
		t.Fatal("codec private working directory leaked", err)
	}
	// Results from an invalid request are sanitized and the codec stays a one-shot
	// child process; it cannot fall back to importing the legacy service.
	_, err = codec.Decode(context.Background(), "invalid.pptx", []byte("not zip"))
	if err == nil {
		t.Fatal("corrupt PPTX accepted")
	}
	input, err := files["ppt/presentation.xml"].Open()
	if err != nil {
		t.Fatal(err)
	}
	_, err = io.Copy(io.Discard, input)
	input.Close()
	if err != nil {
		t.Fatal(err)
	}
}
