package storage

import (
	"context"
	"encoding/json"
	"testing"
)

func TestPinnedTemplateSnapshotSurvivesLibraryDeletion(t *testing.T) {
	store, _, _ := fixture(t)
	ctx := context.Background()
	template, err := store.LibraryWrite(ctx, "owner", "templates", "", "template-create", LibraryBody{Title: "Synthetic template", Definition: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	replay, err := store.LibraryWrite(ctx, "owner", "templates", "", "template-create", LibraryBody{Title: "Synthetic template", Definition: json.RawMessage(`{}`)})
	if err != nil || replay.ID != template.ID {
		t.Fatal("template receipt replay", replay, err)
	}
	if _, err := store.LibraryGet(ctx, "other-owner", "templates", template.ID); err == nil {
		t.Fatal("foreign template read")
	}
	project, err := store.LibraryDocument(ctx, "owner", "templates", template.ID, "document-create", "Derived document", 0, allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]any
	if err := json.Unmarshal(project.Document, &doc); err != nil {
		t.Fatal(err)
	}
	binding := doc["template"].(map[string]any)
	if binding["template_id"] != template.ID {
		t.Fatal("source binding lost")
	}
	if err := store.LibraryDelete(ctx, "owner", "templates", template.ID, "template-delete", 0); err != nil {
		t.Fatal(err)
	}
	if err := store.LibraryDelete(ctx, "owner", "templates", template.ID, "template-delete", 0); err != nil {
		t.Fatal("template deletion receipt lost", err)
	}
	current, err := store.Get(ctx, "owner", project.ID)
	if err != nil {
		t.Fatal("snapshot depended on deleted template", err)
	}
	saved, err := store.Put(ctx, "owner", project.ID, "save-derived", current.Title, 0, current.Document, allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	json.Unmarshal(saved.Document, &doc)
	binding = doc["template"].(map[string]any)
	if binding["template_id"] != nil || binding["snapshot"] == nil {
		t.Fatal("deleted source was not detached while retaining snapshot")
	}
}
func TestLibraryRevisionIsolationAndExampleCopies(t *testing.T) {
	store, _, _ := fixture(t)
	ctx := context.Background()
	template, err := store.LibraryWrite(ctx, "owner", "templates", "", "v2-create", LibraryBody{Title: "Native template", Definition: json.RawMessage(`{"version":2}`)})
	if err != nil {
		t.Fatal(err)
	}
	expected := int64(0)
	if _, err := store.LibraryWrite(ctx, "owner", "templates", template.ID, "downgrade", LibraryBody{Title: "Wrong", Expected: &expected, Definition: json.RawMessage(`{"version":1}`)}); err == nil {
		t.Fatal("native template downgraded")
	}
	example, err := store.LibraryWrite(ctx, "owner", "examples", "", "example-create", LibraryBody{Title: "Synthetic example", Description: "Retained description", Document: json.RawMessage(emptyDocument)})
	if err != nil {
		t.Fatal(err)
	}
	copy, err := store.LibraryDocument(ctx, "owner", "examples", example.ID, "copy-once", "Independent copy", 0, allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	if copy.ID == example.ID {
		t.Fatal("example was reused as a mutable project")
	}
	example.Title = "Renamed"
	updated, err := store.LibraryWrite(ctx, "owner", "examples", example.ID, "example-save", LibraryBody{Title: example.Title, Description: example.Description, Document: example.Document, Expected: &expected})
	if err != nil || updated.Revision != 1 {
		t.Fatal(updated, err)
	}
	if _, err := store.LibraryWrite(ctx, "owner", "examples", example.ID, "stale", LibraryBody{Title: "Stale", Document: example.Document, Expected: &expected}); err == nil {
		t.Fatal("stale library write accepted")
	}
	own, err := store.LibraryList(ctx, "owner", "examples", "", 0, 24)
	if err != nil || own.Total != 1 || own.Items[0].Description != "Retained description" {
		t.Fatal(own, err)
	}
	foreign, err := store.LibraryList(ctx, "other-owner", "examples", "", 0, 24)
	if err != nil || foreign.Total != 0 {
		t.Fatal("library list crossed accounts", foreign, err)
	}
	current, err := store.Get(ctx, "owner", copy.ID)
	if err != nil || current.Title != "Independent copy" {
		t.Fatal("example update changed independent copy", current, err)
	}
}
