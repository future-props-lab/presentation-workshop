package document

import (
	"encoding/json"
	"reflect"
	"slices"
	"testing"
)

func TestReferencesIncludeArchivedSlideAndBothTemplateLayers(t *testing.T) {
	element := func(id, kind string) Object {
		return Object{
			"id": "element-" + id, "kind": kind, "asset_id": id,
			"x": 0, "y": 0, "width": 100, "height": 100, "rotation": 0, "locked": false,
			"fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 0, "paragraphs": []any{},
			"crop": Object{"left": 0, "right": 0, "top": 0, "bottom": 0},
		}
	}
	scene := func(id string) Object { return Object{"elements": []any{element(id, "image")}} }
	video := element("video", "video")
	video["media"] = Object{"poster_asset_id": "poster"}
	video["paint"] = Object{"type": "image", "asset_id": "paint"}
	// Overriding a page type replaces its whole layout. Its pinned scene and
	// defaults still belong to the saved document, even if never rendered.
	cover := Object{"background_asset_id": "pinned-background", "scene": scene("scene"), "defaults": scene("default")}
	snapshot := Object{
		"version": 2, "global_scene": scene("global"),
		"fixed":   []any{Object{"id": "logo", "kind": "image", "asset_id": "fixed"}},
		"layouts": Object{"cover": cover, "toc": Object{}, "section": Object{}, "content": Object{}, "ending": Object{}},
	}
	slide := Object{
		"id": "slide", "background": "#FFFFFF", "notes": "", "elements": []any{video},
		"image_asset_id": "slide-image", "reference": Object{"asset_id": "archive"},
		"background_style": Object{"type": "image", "asset_id": "slide-background"},
	}
	raw, err := json.Marshal(Object{
		"version": 5, "width": 1280, "height": 720, "slides": []any{slide},
		"template":           Object{"name": "Synthetic", "snapshot": snapshot},
		"template_overrides": Object{"layouts": Object{"cover": Object{"background_asset_id": "effective-background"}}},
	})
	if err != nil {
		t.Fatal(err)
	}
	doc, err := Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	// Unknown metadata is outside the wire schema and cannot grant ownership.
	doc.Value["metadata"] = Object{"asset_id": "unrelated"}
	want := []string{
		"archive", "default", "effective-background", "fixed", "global", "paint",
		"pinned-background", "poster", "scene", "slide-background", "slide-image", "video",
	}
	kinds := map[string][]string{}
	for _, id := range want {
		kinds[id] = []string{"image"}
	}
	kinds["video"] = []string{"video"}
	if refs, err := doc.References(); err != nil || !reflect.DeepEqual(refs, kinds) {
		t.Fatalf("References() = %v, %v; want %v", refs, err, kinds)
	}
	if ids, err := doc.AssetIDs(); err != nil || !slices.Equal(ids, want) {
		t.Fatalf("AssetIDs() = %v, %v; want %v", ids, err, want)
	}
}

func TestReferencesIgnoreDetachedTemplateOverrides(t *testing.T) {
	doc, err := Normalize([]byte(`{"version":5,"width":1280,"height":720,"slides":[{"id":"slide","background":"#FFFFFF","notes":"","elements":[]}],
 "template":null,"template_overrides":{"layouts":{"cover":{"background_asset_id":"inactive"}}}}`))
	if err != nil {
		t.Fatal(err)
	}
	if refs, err := doc.References(); err != nil || len(refs) != 0 {
		t.Fatalf("References() = %v, %v", refs, err)
	}
	if ids, err := doc.AssetIDs(); err != nil || len(ids) != 0 {
		t.Fatalf("AssetIDs() = %v, %v", ids, err)
	}
}
