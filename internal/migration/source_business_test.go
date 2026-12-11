package migration

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/sourcebusiness"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func sourceSQL(t *testing.T, db *sql.DB, q string, args ...any) {
	t.Helper()
	if _, e := db.Exec(q, args...); e != nil {
		t.Fatal(e)
	}
}
func sourceDB(t *testing.T, path string) *sql.DB {
	t.Helper()
	dir, e := filepath.EvalSymlinks(filepath.Dir(path))
	if e != nil {
		t.Fatal(e)
	}
	os.Chmod(dir, 0700)
	path = filepath.Join(dir, filepath.Base(path))
	db, e := sqlite.Create(context.Background(), path)
	if e != nil {
		t.Fatal(e)
	}
	if e = sqlite.Apply(context.Background(), db, "presentation", schema.Registries()["presentation"][:sourceLedgerLength]); e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() { db.Close() })
	return db
}

// Required unrelated columns get neutral synthetic values. These are real
// frozen-schema rows, not an oracle for all HTTP/Pydantic validation rules.
func sourceRow(t *testing.T, db *sql.DB, table string, values map[string]any) {
	t.Helper()
	rows, e := db.Query("PRAGMA table_info(" + quote(table) + ")")
	if e != nil {
		t.Fatal(e)
	}
	cols := []string{}
	args := []any{}
	for rows.Next() {
		var cid, nn, pk int
		var name, kind string
		var def any
		if rows.Scan(&cid, &name, &kind, &nn, &def, &pk) != nil {
			t.Fatal("columns")
		}
		v, ok := values[name]
		if !ok && (nn == 0 || def != nil) {
			continue
		}
		if !ok {
			switch kind {
			case "INTEGER", "BOOLEAN":
				v = 0
			case "JSON":
				v = "{}"
			default:
				v = "synthetic"
				if name == "state" {
					switch table {
					case "video_asset_intakes", "video_motion_handoffs":
						v = "pending"
					case "video_import_batches":
						v = "staging"
					case "video_segment_deliveries":
						v = "preparing"
					case "video_reference_mutations":
						v = "prepared"
					}
				}
			}
		}
		cols = append(cols, quote(name))
		args = append(args, v)
	}
	rows.Close()
	sourceSQL(t, db, "INSERT INTO "+quote(table)+"("+strings.Join(cols, ",")+") VALUES("+strings.TrimSuffix(strings.Repeat("?,", len(cols)), ",")+")", args...)
}
func sourceEvidence(t *testing.T, path string) sourcebusiness.FileEvidence {
	t.Helper()
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	return sourcebusiness.FileEvidence{Path: path, Bytes: int64(len(b)), SHA256: hashString(b)}
}
func sourceFixture(t *testing.T) (sourcebusiness.Request, *sql.DB) {
	t.Helper()
	root, e := filepath.EvalSymlinks(t.TempDir())
	if e != nil {
		t.Fatal(e)
	}
	source := filepath.Join(root, "frozen")
	scratch := filepath.Join(root, "scratch")
	os.Mkdir(source, 0700)
	os.Mkdir(scratch, 0700)
	path := filepath.Join(source, filepath.FromSlash(SourceBusinessPath))
	if e = os.MkdirAll(filepath.Dir(path), 0700); e != nil {
		t.Fatal(e)
	}
	db := sourceDB(t, path)
	return sourcebusiness.Request{SnapshotRoot: source, Database: sourcebusiness.FileEvidence{Path: path}, Manifest: sourcebusiness.FileEvidence{Path: filepath.Join(root, "manifest.json")}, TempDir: scratch}, db
}
func freezeFixture(t *testing.T, q sourcebusiness.Request, db *sql.DB) sourcebusiness.Request {
	t.Helper()
	if e := db.Close(); e != nil {
		t.Fatal(e)
	}
	os.Chmod(q.Database.Path, 0400)
	q.Database = sourceEvidence(t, q.Database.Path)
	b, _ := json.Marshal(map[string]any{"files": map[string]any{SourceBusinessPath: map[string]any{"bytes": q.Database.Bytes, "sha256": q.Database.SHA256, "mode": 0400}}, "symlinks": map[string]string{}})
	if e := os.WriteFile(q.Manifest.Path, b, 0600); e != nil {
		t.Fatal(e)
	}
	q.Manifest = sourceEvidence(t, q.Manifest.Path)
	return q
}
func rawJSON(t *testing.T, v any) string {
	t.Helper()
	b, e := json.Marshal(v)
	if e != nil {
		t.Fatal(e)
	}
	return string(b)
}
func imageElement(id, asset string) map[string]any {
	return map[string]any{"id": id, "kind": "image", "x": 0, "y": 0, "width": 100, "height": 100, "asset_id": asset, "rotation": 0, "locked": false, "fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 0, "paragraphs": []any{}, "crop": map[string]any{"left": 0, "right": 0, "top": 0, "bottom": 0}}
}
func docValue(asset string) map[string]any {
	return map[string]any{"version": 5, "width": 1280, "height": 720, "slides": []any{map[string]any{"id": "slide", "background": "#FFFFFF", "notes": "", "elements": []any{imageElement("image", asset)}}}}
}
func templateValue(t *testing.T) map[string]any {
	t.Helper()
	v, e := document.NormalizeTemplate([]byte(`{"version":2}`))
	if e != nil {
		t.Fatal(e)
	}
	v["global_scene"].(map[string]any)["elements"] = []any{imageElement("global", "template-global")}
	layout := v["layouts"].(map[string]any)["content"].(map[string]any)
	layout["background_asset_id"] = "template-background"
	layout["scene"].(map[string]any)["elements"] = []any{imageElement("scene", "template-scene")}
	layout["defaults"].(map[string]any)["elements"] = []any{imageElement("defaults", "template-default")}
	v["fixed"] = []any{map[string]any{"id": "fixed", "kind": "image", "asset_id": "template-fixed"}}
	return v
}
func presentationRows(t *testing.T, db *sql.DB) {
	doc := docValue("current-image")
	slide := doc["slides"].([]any)[0].(map[string]any)
	slide["image_asset_id"] = "archived-slide-image"
	slide["reference"] = map[string]any{"asset_id": "slide-reference"}
	slide["background_style"] = map[string]any{"type": "image", "asset_id": "slide-background"}
	elements := slide["elements"].([]any)
	image := elements[0].(map[string]any)
	image["hidden"] = true
	image["paint"] = map[string]any{"type": "image", "asset_id": "element-paint"}
	video := imageElement("video", "embedded-video")
	video["kind"] = "video"
	video["media"] = map[string]any{"poster_asset_id": "video-poster"}
	slide["elements"] = append(elements, video)
	definition := templateValue(t)
	doc["template"] = map[string]any{"name": "pinned", "template_id": "deleted-library-template", "snapshot": definition}
	doc["template_overrides"] = map[string]any{"fixed": []any{map[string]any{"id": "override", "kind": "image", "asset_id": "effective-fixed"}}}
	if _, err := document.Normalize([]byte(rawJSON(t, doc))); err != nil {
		t.Fatal("synthetic document", err)
	}
	sourceRow(t, db, "presentation_projects", map[string]any{"id": "project-a", "owner_user_id": "owner-a", "document": rawJSON(t, doc)})
	sourceRow(t, db, "presentation_projects", map[string]any{"id": "project-b", "owner_user_id": "owner-b", "document": rawJSON(t, docValue("other-owner"))})
	sourceRow(t, db, "presentation_examples", map[string]any{"id": "example-a", "owner_user_id": "owner-a", "document": rawJSON(t, docValue("example-image"))})
	sourceRow(t, db, "presentation_templates", map[string]any{"id": "template-a", "owner_user_id": "owner-a", "definition": rawJSON(t, definition)})
	sourceRow(t, db, "project_operation_receipts", map[string]any{"owner_user_id": "owner-a", "resource_kind": "presentation", "resource_id": "deleted-project", "request_id": "historical-op", "result": rawJSON(t, map[string]any{"id": "deleted-project", "document": docValue("history-image")})})
	sourceRow(t, db, "presentation_import_batches", map[string]any{"owner_user_id": "owner-a", "batch_id": "import-a", "state": "commit", "result": rawJSON(t, map[string]any{"id": "not-yet-published-project", "document": docValue("import-image")})})
	sourceRow(t, db, "presentation_reference_mutations", map[string]any{"owner_user_id": "owner-a", "request_id": "retention-a", "asset_intent_id": "assets-intent", "change": `{"resource_kind":"example","resource_id":"deleted-example","asset_ids":["history-pin"],"metadata_asset_ids":["metadata-pin"],"carried_asset_ids":["carried-pin"]}`})
	sourceRow(t, db, "presentation_migration_receipts", map[string]any{"owner_user_id": "owner-a", "run_id": "run", "dataset": "projects", "batch_id": "migration-batch", "receipt": `{"record_count":1,"sha256":"not-an-asset"}`})
	sourceSQL(t, db, `CREATE TABLE unknown_archive(owner_user_id TEXT,body TEXT);INSERT INTO unknown_archive VALUES('owner-b','private-other-body')`)
}

func TestSourceBusinessDenseNativeDocumentWithinExistingByteLimit(t *testing.T) {
	q, db := sourceFixture(t)
	doc := docValue("dense-original")
	slides := []any{}
	for page := 0; page < 50; page++ {
		slide := docValue("dense-original")["slides"].([]any)[0].(map[string]any)
		slide["id"] = fmt.Sprintf("slide-%d", page)
		elements := []any{}
		for item := 0; item < 200; item++ {
			elements = append(elements, imageElement(fmt.Sprintf("element-%d-%d", page, item), "dense-original"))
		}
		slide["elements"] = elements
		slides = append(slides, slide)
	}
	doc["slides"] = slides
	raw := []byte(rawJSON(t, doc))
	if len(raw) >= 8<<20 {
		t.Fatal("fixture exceeds native document limit")
	}
	// The document model independently accepts this dense, fully editable deck.
	if _, e := document.Normalize(raw); e != nil {
		t.Fatal(e)
	}
	sourceRow(t, db, "presentation_projects", map[string]any{"id": "dense-project", "owner_user_id": "owner-a", "document": string(raw)})
	q = freezeFixture(t, q, db)
	count := 0
	s, e := ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(f SourceBusinessFact) error {
		if f.Kind == "asset" && f.ID == "dense-original" {
			count++
		}
		return nil
	})
	if e != nil || !s.DatabaseReferencesComplete || count != 1 {
		t.Fatal("dense source rejected", e)
	}
}
func TestSourceBusinessPresentationCurrentAndHistoricalClosure(t *testing.T) {
	q, db := sourceFixture(t)
	presentationRows(t, db)
	q = freezeFixture(t, q, db)
	facts := map[string]SourceBusinessFact{}
	s, e := ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(f SourceBusinessFact) error { facts[f.ID] = f; return nil })
	if e != nil || !s.SourceAttested || !s.DatabaseReferencesComplete || s.BundleComplete || len(s.Rows) != 7 || s.ArchiveTables["unknown_archive"] != 1 {
		t.Fatalf("closure %v %+v", e, s)
	}
	for _, id := range []string{"current-image", "archived-slide-image", "slide-reference", "slide-background", "element-paint", "embedded-video", "video-poster", "template-global", "template-background", "template-scene", "template-default", "template-fixed", "effective-fixed", "example-image", "history-image", "import-image", "history-pin", "metadata-pin", "carried-pin", "assets-intent", "import-a"} {
		if _, ok := facts[id]; !ok {
			t.Error("missing synthetic reference", id)
		}
	}
	if !facts["history-image"].Archived || !facts["import-image"].Archived || !facts["history-pin"].Archived || facts["current-image"].Archived {
		t.Fatal("current versus absent history scope")
	}
	if len(facts["embedded-video"].MediaKinds) != 1 || facts["embedded-video"].MediaKinds[0] != "video" {
		t.Fatal("media type lost")
	}
	for _, id := range []string{"other-owner", "private-other-body", "not-an-asset", "deleted-library-template"} {
		if _, ok := facts[id]; ok {
			t.Fatal("non-slot/foreign selected")
		}
	}
	b, _ := json.Marshal(s)
	if strings.Contains(string(b), "owner-a") || strings.Contains(string(b), "current-image") {
		t.Fatal("summary private")
	}
	if _, e = json.Marshal(facts["current-image"]); e == nil {
		t.Fatal("fact exposed")
	}
	if strings.Contains(fmt.Sprint(facts["current-image"]), "current-image") {
		t.Fatal("format exposed")
	}
	again, e := ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(SourceBusinessFact) error { return nil })
	if e != nil || again.SHA256 != s.SHA256 {
		t.Fatal("repeat changed facts")
	}
}
func TestSourceBusinessPresentationRejectsUnsafeFacts(t *testing.T) {
	for name, mutate := range map[string]func(*testing.T, *sql.DB){
		"ledger": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE _fpl_service_schema SET checksum='changed' WHERE position=0`)
		},
		"columns": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `ALTER TABLE presentation_examples ADD COLUMN unknown TEXT`)
		},
		"operation_owner": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE project_operation_receipts SET resource_id='project-b',result=?`, rawJSON(t, map[string]any{"id": "project-b", "document": docValue("other-owned")}))
		},
		"import_owner": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE presentation_import_batches SET result=?`, rawJSON(t, map[string]any{"id": "project-b", "document": docValue("other-owned")}))
		},
		"receipt_binding": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE project_operation_receipts SET resource_id='different'`)
		},
		"json": func(t *testing.T, d *sql.DB) { sourceSQL(t, d, `UPDATE presentation_projects SET document='{bad'`) },
		"duplicate_json": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE presentation_projects SET document='{"version":5,"version":3,"slides":[]}'`)
		},
		"invalid_document": func(t *testing.T, d *sql.DB) {
			sourceSQL(t, d, `UPDATE presentation_projects SET document='{"version":99,"slides":[]}'`)
		},
	} {
		t.Run(name, func(t *testing.T) {
			q, db := sourceFixture(t)
			presentationRows(t, db)
			mutate(t, db)
			q = freezeFixture(t, q, db)
			s, e := ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(SourceBusinessFact) error { return nil })
			if e == nil || s.SourceAttested {
				t.Fatal("unsafe source accepted")
			}
		})
	}
}
