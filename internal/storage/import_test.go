package storage

import (
	"context"
	"encoding/json"
	"sync"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
)

func parsedPackage(t *testing.T) exchange.Parsed {
	t.Helper()
	doc, err := document.Normalize([]byte(`{"version":3,"width":1280,"height":720,"slides":[{"id":"first","background":"#FFFFFF","notes":"Keep notes","elements":[{"id":"vector","kind":"vector","x":10,"y":20,"width":100,"height":100,"rotation":0,"locked":false,"fill":"#FFFFFF","stroke":"#000000","stroke_width":0,"paragraphs":[],"asset_id":"original","crop":{"left":0,"right":0,"top":0,"bottom":0},"link":{"type":"slide","target":"second"}}]},{"id":"second","background":"#FFFFFF","notes":"Second","elements":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	raw, err := exchange.Package("Synthetic import", doc, map[string]exchange.File{"original": {Filename: "original.svg", MIME: "image/svg+xml", Content: []byte(`<svg width="20" height="20"><rect width="20" height="20" fill="blue"/></svg>`)}})
	if err != nil {
		t.Fatal(err)
	}
	parsed, err := exchange.Native("synthetic.fplppt", raw)
	if err != nil {
		t.Fatal(err)
	}
	return parsed
}
func importedAsset(t *testing.T, p Project) string {
	t.Helper()
	var doc map[string]any
	if err := json.Unmarshal(p.Document, &doc); err != nil {
		t.Fatal(err)
	}
	pages := doc["slides"].([]any)
	first := pages[0].(map[string]any)
	second := pages[1].(map[string]any)
	element := first["elements"].([]any)[0].(map[string]any)
	if first["id"] == "first" || second["id"] == "second" || element["link"].(map[string]any)["target"] != second["id"] || first["notes"] != "Keep notes" {
		t.Fatal("independent editable scene remapping lost links or notes")
	}
	return element["asset_id"].(string)
}

func TestNativeImportPublishesOriginalsAndOneProjectOnce(t *testing.T) {
	store, db, _ := fixture(t)
	ctx := context.Background()
	parsed := parsedPackage(t)
	if err := store.ValidateImportPreview(ctx, "owner", parsed); err != nil {
		t.Fatal(err)
	}
	var workers sync.WaitGroup
	results := make(chan Project, 10)
	for range 10 {
		workers.Go(func() {
			result, err := store.ImportAuthorized(ctx, "owner", "once", parsed, false, allowImport)
			if err != nil {
				t.Error(err)
				return
			}
			results <- result
		})
	}
	workers.Wait()
	close(results)
	var result Project
	for next := range results {
		if result.ID != "" && result.ID != next.ID {
			t.Fatal("import replay duplicated project")
		}
		result = next
	}
	if result.ID == "" {
		t.Fatal("no import completed")
	}
	deny := func() error { return fault.New(401, "unauthorized", "synthetic revoke") }
	if saved, err := store.ImportAuthorized(ctx, "owner", "once", parsed, false, deny); err == nil || saved.ID != "" {
		t.Fatal("file-backed receipt exposed after revocation")
	}
	id := importedAsset(t, result)
	if id == "original" {
		t.Fatal("external asset ID reused")
	}
	if _, err := store.Assets.Describe(ctx, "other-owner", id); err == nil {
		t.Fatal("import leaked original across accounts")
	}
	content, _, err := store.Assets.Content(ctx, "owner", id)
	if err != nil {
		t.Fatal(err)
	}
	content.Close()
	var count int
	if err := db.QueryRowContext(ctx, "SELECT count(*) FROM presentation_projects").Scan(&count); err != nil || count != 1 {
		t.Fatal("duplicate publication", count, err)
	}
	if err := store.Assets.DeleteLibraryFile(ctx, "owner", id, 0); err == nil {
		t.Fatal("imported original missing reference protection")
	}
	if err := store.Delete(ctx, "owner", result.ID, "delete-import", 0, allowProjectWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Assets.Describe(ctx, "owner", id); err != nil {
		t.Fatal("project deletion removed imported original", err)
	}
}
func TestImportKnownCommitRecoversWithoutReparsingOrLosingOriginals(t *testing.T) {
	t.Run("original connection", func(t *testing.T) { verifyKnownCommit(t, false) })
	t.Run("replacement connection", func(t *testing.T) { verifyKnownCommit(t, true) })
}

func verifyKnownCommit(t *testing.T, reconnect bool) {
	t.Helper()
	store, db, files := fixture(t)
	ctx := t.Context()
	parsed := parsedPackage(t)
	if _, err := files.ExecContext(ctx, `CREATE TRIGGER synthetic_publish_unavailable BEFORE INSERT ON visual_assets BEGIN SELECT RAISE(ABORT,'synthetic unavailable'); END`); err != nil {
		t.Fatal(err)
	}
	_, err := store.ImportAuthorized(ctx, "owner", "recover-once", parsed, false, allowImport)
	if err == nil {
		t.Fatal("unavailable asset publication reported success")
	}
	key, _ := importIDs("owner", "recover-once")
	var state string
	if err := db.QueryRowContext(ctx, "SELECT state FROM presentation_import_batches WHERE owner_user_id='owner' AND batch_id=?", key.BatchID).Scan(&state); err != nil || state != "commit" {
		t.Fatal("durable source commit was reversed", state, err)
	}
	var count int
	db.QueryRowContext(ctx, "SELECT count(*) FROM presentation_projects").Scan(&count)
	if count != 0 {
		t.Fatal("project became visible before original publication")
	}
	if _, err := files.ExecContext(ctx, "DROP TRIGGER synthetic_publish_unavailable"); err != nil {
		t.Fatal(err)
	}
	if reconnect {
		// Drop the idle SQLite connection, including its TEMP state, while
		// retaining the same provider-owned pool and durable reservation.
		db.SetMaxIdleConns(0)
		if n := db.Stats().OpenConnections; n != 0 {
			t.Fatal("connection still in use", n)
		}
		db.SetMaxIdleConns(1)
	}
	reopened := New(db, store.Assets, store.References)
	if err := reopened.RecoverImportsExclusive(ctx); err != nil {
		t.Fatal(err)
	}
	// Deliberately omit all candidate assets: a completed operation returns its
	// stored result before re-entering parsing or staging.
	replay := exchange.Parsed{SourceSHA: parsed.SourceSHA}
	project, err := reopened.ImportAuthorized(ctx, "owner", "recover-once", replay, false, allowImport)
	if err != nil {
		t.Fatal(err)
	}
	id := importedAsset(t, project)
	if _, err := store.Assets.Describe(ctx, "owner", id); err != nil {
		t.Fatal("recovery lost original", err)
	}
	if err := reopened.RecoverImportsExclusive(ctx); err != nil {
		t.Fatal("recovery replay", err)
	}
	db.QueryRowContext(ctx, "SELECT count(*) FROM presentation_projects").Scan(&count)
	if count != 1 {
		t.Fatal("recovery duplicated project")
	}
}
func TestImportRevocationBeforeSourceCommitAbortsPrivateFiles(t *testing.T) {
	store, db, files := fixture(t)
	ctx := context.Background()
	parsed := parsedPackage(t)
	_, err := store.ImportAuthorized(ctx, "owner", "revoked", parsed, false, func() error { return fault.New(401, "unauthorized", "synthetic revoke") })
	if err == nil {
		t.Fatal("revoked import was committed")
	}
	for _, table := range []string{"presentation_projects"} {
		var count int
		db.QueryRowContext(ctx, "SELECT count(*) FROM "+table).Scan(&count)
		if count != 0 {
			t.Fatal("revoked import visible")
		}
	}
	var count int
	files.QueryRowContext(ctx, "SELECT count(*) FROM visual_assets").Scan(&count)
	if count != 0 {
		t.Fatal("revoked originals visible")
	}
	files.QueryRowContext(ctx, "SELECT count(*) FROM asset_file_deletions WHERE status='queued'").Scan(&count)
	if count != 1 {
		t.Fatal("known abort did not retain cleanup receipt", count)
	}
}
func TestInterruptedImportStagingIsAbortedUnderLifetimeLock(t *testing.T) {
	store, db, _ := fixture(t)
	ctx := context.Background()
	key, _ := importIDs("owner", "interrupted")
	key.SourceSHA = "0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	if _, err := db.ExecContext(ctx, "INSERT INTO presentation_import_batches(owner_user_id,batch_id,source_sha256,state,updated_at) VALUES(?,?,?,'staging',?)", "owner", key.BatchID, key.SourceSHA, now()); err != nil {
		t.Fatal(err)
	}
	if err := store.RecoverImportsExclusive(ctx); err != nil {
		t.Fatal(err)
	}
	var state string
	if err := db.QueryRowContext(ctx, "SELECT state FROM presentation_import_batches").Scan(&state); err != nil || state != "discarded" {
		t.Fatal("interrupted staging was replayed", state, err)
	}
	_, err := store.Assets.SettlePresentationArchive(ctx, "owner", assets.ArchiveKey{BatchID: key.BatchID, SourceSHA: key.SourceSHA}, false, "")
	if err != nil {
		t.Fatal("recovery outcome lost", err)
	}
}

func allowImport() error { return nil }

func TestProjectCreationRequiresAuthorization(t *testing.T) {
	store, db, _ := fixture(t)
	ctx := context.Background()
	if _, err := store.Create(ctx, "owner", "missing", "Synthetic", json.RawMessage(emptyDocument), nil); err == nil {
		t.Fatal("creation without authorization")
	}
	if _, err := store.ImportAuthorized(ctx, "owner", "missing", parsedPackage(t), false, nil); err == nil {
		t.Fatal("import without authorization")
	}
	var n int
	if err := db.QueryRow("SELECT count(*) FROM project_operation_receipts").Scan(&n); err != nil || n != 0 {
		t.Fatal("reserved without authorization", n, err)
	}
}
