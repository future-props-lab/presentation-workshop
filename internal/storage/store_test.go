package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
)

const emptyDocument = `{"version":3,"width":1280,"height":720,"slides":[{"id":"slide","background":"#FFFFFF","notes":"","elements":[]}]}`

func fixture(t *testing.T) (*Store, *sql.DB, *sql.DB) {
	t.Helper()
	ctx := context.Background()
	root, _ := filepath.EvalSymlinks(t.TempDir())
	os.Chmod(root, 0700)
	if err := schema.Initialize(ctx, root); err != nil {
		t.Fatal(err)
	}
	db, err := schema.Open(ctx, root, "presentation")
	if err != nil {
		t.Fatal(err)
	}
	filesDB, err := schema.Open(ctx, root, "assets")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { filesDB.Close(); db.Close() })
	files, err := assets.New(ctx, filesDB, filepath.Join(root, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := retention.New(db, files, "presentation_reference_mutations", "presentation")
	if err != nil {
		t.Fatal(err)
	}
	return New(db, files, refs), db, filesDB
}
func TestConcurrentCreationAndSceneEditingHaveOneAtomicResult(t *testing.T) {
	store, db, files := fixture(t)
	ctx := context.Background()
	ids := make(chan string, 16)
	var workers sync.WaitGroup
	for range 16 {
		workers.Go(func() {
			project, err := store.Create(ctx, "owner", "create-once", "Synthetic", json.RawMessage(emptyDocument), allowProjectWrite)
			if err != nil {
				t.Error(err)
				return
			}
			ids <- project.ID
		})
	}
	workers.Wait()
	close(ids)
	id := ""
	for next := range ids {
		if id != "" && id != next {
			t.Fatal("creation duplicated")
		}
		id = next
	}
	if id == "" {
		t.Fatal("no creation result")
	}
	if _, err := store.Create(ctx, "owner", "create-once", "Different", json.RawMessage(emptyDocument), allowProjectWrite); err == nil {
		t.Fatal("changed creation input accepted")
	}
	if _, err := store.Get(ctx, "other-owner", id); err == nil {
		t.Fatal("foreign project read")
	}
	batch, err := document.ParseBatch([]byte(`{"expected_revision":0,"request_id":"edit-once","operations":[{"entity":"slide","action":"update","id":"slide","value":{"notes":"saved"}}]}`))
	if err != nil {
		t.Fatal(err)
	}
	results := make(chan Project, 16)
	for range 16 {
		workers.Go(func() {
			project, err := store.Edit(ctx, "owner", id, batch, allowProjectWrite)
			if err != nil {
				t.Error(err)
				return
			}
			results <- project
		})
	}
	workers.Wait()
	close(results)
	for project := range results {
		if project.Revision != 1 {
			t.Fatal("edit repeated", project.Revision)
		}
	}
	current, err := store.Get(ctx, "owner", id)
	if err != nil || current.Revision != 1 {
		t.Fatal(current, err)
	}
	if _, err := store.Put(ctx, "owner", id, "stale", "Stale", 0, json.RawMessage(emptyDocument), allowProjectWrite); err == nil {
		t.Fatal("stale save accepted")
	}
	if err := store.Delete(ctx, "owner", id, "delete-once", 1, allowProjectWrite); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, "owner", id, "delete-once", 1, allowProjectWrite); err != nil {
		t.Fatal("deletion receipt lost", err)
	}
	if _, err := store.Get(ctx, "owner", id); err == nil {
		t.Fatal("deleted project still present")
	}
	for _, state := range []struct {
		db       *sql.DB
		query    string
		expected int
	}{{db, "SELECT count(*) FROM presentation_projects", 0}, {db, "SELECT count(*) FROM project_operation_receipts WHERE resource_kind='presentation' AND result NOT LIKE '%erased%'", 0}, {files, "SELECT count(*) FROM asset_prepared_pins", 0}, {files, "SELECT count(*) FROM asset_reference_sets WHERE deleted=1", 1}} {
		var count int
		if err := state.db.QueryRow(state.query).Scan(&count); err != nil || count != state.expected {
			t.Fatal("transaction state differs", count, state.expected, err)
		}
	}
}
func TestRejectedSourceTransactionRollsBackBusinessAndDoesNotCommitReferences(t *testing.T) {
	store, db, files := fixture(t)
	ctx := context.Background()
	if _, err := db.Exec("CREATE TRIGGER reject_project BEFORE INSERT ON presentation_projects BEGIN SELECT RAISE(ABORT,'synthetic rejection');END"); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, "owner", "rejected", "Synthetic", json.RawMessage(emptyDocument), allowProjectWrite); err == nil {
		t.Fatal("rejected business creation accepted")
	}
	var count int
	db.QueryRow("SELECT count(*) FROM presentation_projects").Scan(&count)
	if count != 0 {
		t.Fatal("business rollback lost")
	}
	files.QueryRow("SELECT count(*) FROM asset_reference_intents WHERE state='committed'").Scan(&count)
	if count != 0 {
		t.Fatal("rolled-back business committed its references")
	}
}

func allowProjectWrite(context.Context) error { return nil }
