package storage

import (
	"context"
	"encoding/json"
	"testing"
)

func TestBundlePublicationIsAtomicAndReplayRetainsBothSnapshots(t *testing.T) {
	store, db, _ := fixture(t)
	ctx := context.Background()
	template := LibraryBody{Title: "Bundled template", Definition: json.RawMessage(`{"version":2}`)}
	example := LibraryBody{Title: "Bundled example", Document: json.RawMessage(emptyDocument)}
	// Fail the second business insert after the first has executed.
	_, err := db.ExecContext(ctx, `CREATE TRIGGER synthetic_bundle_failure BEFORE INSERT ON presentation_examples BEGIN SELECT RAISE(ABORT,'synthetic failure'); END`)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.ImportLibraryBundle(ctx, "owner", "failed-bundle", template, example); err == nil {
		t.Fatal("half bundle published")
	}
	for _, table := range []string{"presentation_templates", "presentation_examples"} {
		var count int
		if err := db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count); err != nil || count != 0 {
			t.Fatal("half transaction survived", table, count, err)
		}
	}
	if _, err := db.ExecContext(ctx, "DROP TRIGGER synthetic_bundle_failure"); err != nil {
		t.Fatal(err)
	}
	bundle, err := store.ImportLibraryBundle(ctx, "owner", "bundle-once", template, example)
	if err != nil {
		t.Fatal(err)
	}
	saved, err := store.ImportLibraryBundle(ctx, "owner", "bundle-once", template, example)
	if err != nil || saved.Template.ID != bundle.Template.ID || saved.Example.ID != bundle.Example.ID {
		t.Fatal("bundle replay duplicated records", err)
	}
	var doc map[string]any
	json.Unmarshal(bundle.Example.Document, &doc)
	if doc["version"] != float64(5) || doc["template"].(map[string]any)["template_id"] != bundle.Template.ID {
		t.Fatal("example did not pin new local template")
	}
	template.Title = "Changed input"
	if _, err := store.ImportLibraryBundle(ctx, "owner", "bundle-once", template, example); err == nil {
		t.Fatal("bundle request ID accepted different content")
	}
	if err := store.LibraryDelete(ctx, "owner", "templates", bundle.Template.ID, "delete-template", 0); err != nil {
		t.Fatal(err)
	}
	copy, err := store.LibraryDocument(ctx, "owner", "examples", bundle.Example.ID, "copy-example", "Independent", 0, allowProjectWrite)
	if err != nil || copy.ID == "" {
		t.Fatal("deleted source template invalidated example snapshot", err)
	}
}
