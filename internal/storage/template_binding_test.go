package storage

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

func bindingRequest(t *testing.T, template string, revision int64) document.Object {
	t.Helper()
	raw, _ := json.Marshal(map[string]any{"expected_revision": 0, "template_id": template, "template_revision": revision, "mappings": []any{map[string]any{"slide_id": "slide", "title": "Explicit title"}}})
	body, err := document.ParseTemplateChange(raw, false)
	if err != nil {
		t.Fatal(err)
	}
	return body
}
func TestTemplatePreviewIsReadOnlyAndApplyReplaysOnce(t *testing.T) {
	store, _, _ := fixture(t)
	ctx := context.Background()
	template, err := store.LibraryWrite(ctx, "owner", "templates", "", "template", LibraryBody{Title: "Template", Definition: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Create(ctx, "owner", "project", "Synthetic", json.RawMessage(emptyDocument), allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	body := bindingRequest(t, template.ID, 0)
	preview, err := store.PreviewTemplate(ctx, "owner", project.ID, body)
	if err != nil {
		t.Fatal(err)
	}
	if len(preview.Affected) != 1 || len(preview.Token) != 64 {
		t.Fatal("incomplete preview", preview)
	}
	current, err := store.Get(ctx, "owner", project.ID)
	if err != nil || string(current.Document) != string(project.Document) || current.Revision != 0 {
		t.Fatal("preview wrote project", err)
	}
	body["preview_token"] = preview.Token
	var workers sync.WaitGroup
	for range 12 {
		workers.Go(func() {
			result, err := store.ApplyTemplate(ctx, "owner", project.ID, "apply-once", body, allowProjectWrite)
			if err != nil || result.Revision != 1 {
				t.Error("apply once", result.Revision, err)
			}
		})
	}
	workers.Wait()
	current, err = store.Get(ctx, "owner", project.ID)
	if err != nil || current.Revision != 1 {
		t.Fatal("replayed apply mutated project", err)
	}
	changed := document.Object{}
	for key, value := range body {
		changed[key] = value
	}
	changed["preview_token"] = "different"
	if _, err := store.ApplyTemplate(ctx, "owner", project.ID, "apply-once", changed, allowProjectWrite); err == nil {
		t.Fatal("operation input changed silently")
	}
}
func TestTemplateRevisionPinnedAfterPrepareAndRollbackDoesNotWriteDocument(t *testing.T) {
	store, db, _ := fixture(t)
	ctx := context.Background()
	template, err := store.LibraryWrite(ctx, "owner", "templates", "", "template", LibraryBody{Title: "Template", Definition: json.RawMessage(`{}`)})
	if err != nil {
		t.Fatal(err)
	}
	project, err := store.Create(ctx, "owner", "project", "Synthetic", json.RawMessage(emptyDocument), allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	body := bindingRequest(t, template.ID, 0)
	preview, err := store.PreviewTemplate(ctx, "owner", project.ID, body)
	if err != nil {
		t.Fatal(err)
	}
	body["preview_token"] = preview.Token
	// Simulates a different request updating the template after preview recompute,
	// while Assets prepares the outgoing reference transaction.
	_, err = db.ExecContext(ctx, `CREATE TRIGGER synthetic_template_race AFTER INSERT ON presentation_reference_mutations BEGIN UPDATE presentation_templates SET revision=revision+1; END`)
	if err != nil {
		t.Fatal(err)
	}
	_, err = store.ApplyTemplate(ctx, "owner", project.ID, "racing-apply", body, allowProjectWrite)
	var public *fault.Error
	if !errors.As(err, &public) || public.Code != "template_preview_stale" {
		t.Fatal("target revision was not pinned", err)
	}
	current, err := store.Get(ctx, "owner", project.ID)
	if err != nil || current.Revision != 0 || string(current.Document) != string(project.Document) {
		t.Fatal("failed pin wrote body", err)
	}
	var state string
	if err := db.QueryRowContext(ctx, `SELECT state FROM presentation_reference_mutations ORDER BY created_at DESC LIMIT 1`).Scan(&state); err != nil || state != "delivered" {
		t.Fatal("known rollback did not settle pin", state, err)
	}
}
