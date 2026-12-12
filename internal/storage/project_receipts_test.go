package storage

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
)

func assertReceiptFault(t *testing.T, got Project, err error, status int) {
	t.Helper()
	var p *fault.Error
	if !errors.As(err, &p) || p.Status != status || got.ID != "" || len(got.Document) != 0 {
		t.Fatalf("expected %d without document, got ID %q, error %v", status, got.ID, err)
	}
}

func TestDeletedProjectCannotReplaySaveOrTemplate(t *testing.T) {
	for _, kind := range []string{"save", "template"} {
		t.Run(kind, func(t *testing.T) {
			s, db, _ := fixture(t)
			ctx := context.Background()
			project, err := s.Create(ctx, "owner", "original", "Original", json.RawMessage(emptyDocument), allowProjectWrite)
			if err != nil {
				t.Fatal(err)
			}
			save := func() (Project, error) {
				return s.Put(ctx, "owner", project.ID, "change", "Updated", 0, project.Document, allowProjectWrite)
			}
			if kind == "template" {
				src, err := s.LibraryWrite(ctx, "owner", "templates", "", "template", LibraryBody{Title: "Template", Definition: json.RawMessage(`{}`)})
				if err != nil {
					t.Fatal(err)
				}
				body := bindingRequest(t, src.ID, 0)
				preview, err := s.PreviewTemplate(ctx, "owner", project.ID, body)
				if err != nil {
					t.Fatal(err)
				}
				body["preview_token"] = preview.Token
				save = func() (Project, error) {
					return s.ApplyTemplate(ctx, "owner", project.ID, "change", body, allowProjectWrite)
				}
			}
			updated, err := save()
			if err != nil || updated.Revision != 1 {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, "owner", project.ID, "remove", 1, allowProjectWrite); err != nil {
				t.Fatal(err)
			}
			got, err := save()
			assertReceiptFault(t, got, err, 410)
			var n int
			if err := db.QueryRow("SELECT count(*) FROM temp.fpl_session_operation_results WHERE owner='owner' AND resource=? AND request='change'", project.ID).Scan(&n); err != nil || n != 0 {
				t.Fatal("deleted document retained in session", n, err)
			}
			// Legacy versions kept full save results even after permanent deletion.
			raw, err := json.Marshal(updated)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = db.Exec("UPDATE project_operation_receipts SET result=? WHERE owner_user_id='owner' AND resource_id=? AND request_id='change'", string(raw), project.ID); err != nil {
				t.Fatal(err)
			}
			got, err = save()
			assertReceiptFault(t, got, err, 410)
		})
	}
}

func TestDeletingImportClearsOnlyRelatedResults(t *testing.T) {
	for _, kind := range []string{"document", "archive"} {
		t.Run(kind, func(t *testing.T) {
			s, db, _ := fixture(t)
			ctx := context.Background()
			parsed := exchange.Parsed{SourceSHA: strings.Repeat("a", 64), Title: "Imported", Document: json.RawMessage(emptyDocument)}
			if kind == "archive" {
				parsed = parsedPackage(t)
			}
			create := func(request string) (Project, error) {
				return s.ImportAuthorized(ctx, "owner", request, parsed, false, allowImport)
			}
			project, err := create("first")
			if err != nil {
				t.Fatal(err)
			}
			other, err := create("other")
			if err != nil {
				t.Fatal(err)
			}
			if err := s.Delete(ctx, "owner", project.ID, "remove", 0, allowProjectWrite); err != nil {
				t.Fatal(err)
			}
			got, err := create("first")
			assertReceiptFault(t, got, err, 410)
			got, err = create("other")
			if err != nil || got.ID != other.ID {
				t.Fatal("unrelated import erased", err)
			}
			var n int
			if err := db.QueryRow("SELECT count(*) FROM temp.fpl_session_operation_results WHERE owner='owner' AND kind='presentation-import' AND request='first'").Scan(&n); err != nil || n != 0 {
				t.Fatal("import result retained", n, err)
			}
		})
	}
}

func TestDerivedCreateReplaysAfterSourceChanges(t *testing.T) {
	for _, kind := range []string{"templates", "examples"} {
		t.Run(kind, func(t *testing.T) {
			s, db, _ := fixture(t)
			ctx := t.Context()
			body := LibraryBody{Title: "Original"}
			if kind == "templates" {
				body.Definition = json.RawMessage(`{}`)
			} else {
				body.Document = json.RawMessage(emptyDocument)
			}
			source, err := s.LibraryWrite(ctx, "owner", kind, "", "source", body)
			if err != nil {
				t.Fatal(err)
			}
			create := func(title string, revision int64, refresh func(context.Context) error) (Project, error) {
				return s.LibraryDocument(ctx, "owner", kind, source.ID, "derived", title, revision, refresh)
			}
			created, err := create("Copy", 0, allowProjectWrite)
			if err != nil {
				t.Fatal(err)
			}
			body.Expected = &source.Revision
			body.Title = "Updated"
			if _, err := s.LibraryWrite(ctx, "owner", kind, source.ID, "update", body); err != nil {
				t.Fatal(err)
			}
			got, err := create("Copy", 0, allowProjectWrite)
			if err != nil || got.ID != created.ID {
				t.Fatal("updated source changed the original receipt", err)
			}
			if err := s.LibraryDelete(ctx, "owner", kind, source.ID, "drop", 1); err != nil {
				t.Fatal(err)
			}
			got, err = create("Copy", 0, allowProjectWrite)
			if err != nil || got.ID != created.ID {
				t.Fatal("deleted source invalidated independent copy", err)
			}
			got, err = create("Changed", 0, allowProjectWrite)
			assertReceiptFault(t, got, err, 409)
			got, err = create("Copy", 1, allowProjectWrite)
			assertReceiptFault(t, got, err, 409)
			got, err = create("Copy", 0, func(context.Context) error { return fault.New(401, "revoked", "revoked") })
			assertReceiptFault(t, got, err, 401)
			if err := s.Delete(ctx, "owner", created.ID, "delete", 0, allowProjectWrite); err != nil {
				t.Fatal(err)
			}
			got, err = create("Copy", 0, allowProjectWrite)
			assertReceiptFault(t, got, err, 410)
			var count int
			if err := db.QueryRow("SELECT count(*) FROM presentation_projects").Scan(&count); err != nil || count != 0 {
				t.Fatal("retry recreated deleted document", count, err)
			}
		})
	}
}

func TestProjectEditRollbackAndRetry(t *testing.T) {
	for _, action := range []string{"put", "delete"} {
		for _, denyAt := range []int{1, 2, 3} {
			t.Run(fmt.Sprintf("%s-%d", action, denyAt), func(t *testing.T) {
				s, _, files := fixture(t)
				ctx := t.Context()
				created, err := s.Create(ctx, "owner", "first", "Original", json.RawMessage(emptyDocument), allowProjectWrite)
				if err != nil {
					t.Fatal(err)
				}
				run := func(check func(context.Context) error) (Project, error) {
					if action == "delete" {
						return Project{}, s.Delete(ctx, "owner", created.ID, "change", 0, check)
					}
					return s.Put(ctx, "owner", created.ID, "change", "Updated", 0, created.Document, check)
				}
				calls := 0
				revoked := func(context.Context) error {
					calls++
					if calls >= denyAt {
						return fault.New(401, "revoked", "revoked")
					}
					return nil
				}
				got, err := run(nil)
				assertReceiptFault(t, got, err, 503)
				got, err = run(revoked)
				assertReceiptFault(t, got, err, 401)
				current, err := s.Get(ctx, "owner", created.ID)
				if err != nil || current.Revision != 0 || current.Title != "Original" {
					t.Fatal("unauthorized write", err)
				}
				var count int
				if err := files.QueryRow("SELECT count(*) FROM asset_prepared_pins").Scan(&count); err != nil || count != 0 {
					t.Fatal("leaked preparation", err)
				}
				if _, err := run(allowProjectWrite); err != nil {
					t.Fatal("same operation retry", err)
				}
				got, err = run(revoked)
				assertReceiptFault(t, got, err, 401)
				if _, err := run(allowProjectWrite); err != nil {
					t.Fatal("authorized replay", err)
				}
			})
		}
	}
}

func TestIgnoredProjectChangeRollsBack(t *testing.T) {
	for _, op := range []string{"UPDATE", "DELETE"} {
		t.Run(op, func(t *testing.T) {
			s, db, _ := fixture(t)
			ctx := t.Context()
			created, err := s.Create(ctx, "owner", "original", "Original", json.RawMessage(emptyDocument), allowProjectWrite)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := db.Exec("CREATE TRIGGER ignore_project BEFORE " + op + " ON presentation_projects BEGIN SELECT RAISE(IGNORE); END"); err != nil {
				t.Fatal(err)
			}
			run := func() (Project, error) {
				if op == "UPDATE" {
					return s.Put(ctx, "owner", created.ID, "change", "Updated", 0, created.Document, allowProjectWrite)
				}
				return Project{}, s.Delete(ctx, "owner", created.ID, "change", 0, allowProjectWrite)
			}
			got, err := run()
			assertReceiptFault(t, got, err, 409)
			if got, err := s.Get(ctx, "owner", created.ID); err != nil || got.Revision != 0 {
				t.Fatal("failed change altered project", err)
			}
			if _, err := db.Exec("DROP TRIGGER ignore_project"); err != nil {
				t.Fatal(err)
			}
			if _, err := run(); err != nil {
				t.Fatal("retry", err)
			}
		})
	}
}

func TestLegacyDerivedCreateReceipt(t *testing.T) {
	s, _, _ := fixture(t)
	ctx := t.Context()
	source, err := s.LibraryWrite(ctx, "owner", "examples", "", "seed", LibraryBody{Title: "Original", Document: json.RawMessage(emptyDocument)})
	if err != nil {
		t.Fatal(err)
	}
	old, err := s.Create(ctx, "owner", "legacy", "Copy", source.Document, allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	actual, err := s.LibraryDocument(ctx, "owner", "examples", source.ID, "legacy", "Copy", 0, allowProjectWrite)
	if err != nil || old.ID != actual.ID {
		t.Fatal("lost existing copy", err)
	}
	actual, err = s.LibraryDocument(ctx, "owner", "examples", source.ID, "legacy", "Other", 0, allowProjectWrite)
	assertReceiptFault(t, actual, err, 409)
}

func TestPublishedArchiveWithoutReceiptChecksProject(t *testing.T) {
	s, db, _ := fixture(t)
	ctx := t.Context()
	parsed := parsedPackage(t)
	read := func() (Project, error) {
		return s.ImportAuthorized(ctx, "owner", "archive", parsed, false, allowImport)
	}
	imported, err := read()
	if err != nil {
		t.Fatal(err)
	}
	// A separate caller can use an operation ID that resembles an inner
	// creation. It must not retire an unrelated file-backed import.
	_, resource := importIDs("owner", "archive")
	other, err := s.Create(ctx, "owner", "import-"+resource, "Separate", json.RawMessage(emptyDocument), allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Delete(ctx, "owner", other.ID, "delete-other", 0, allowProjectWrite); err != nil {
		t.Fatal(err)
	}
	actual, err := read()
	if err != nil || actual.ID != imported.ID {
		t.Fatal("file-backed import lost", err)
	}
	if err := s.Delete(ctx, "owner", imported.ID, "delete", 0, allowProjectWrite); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec("DELETE FROM project_operation_receipts WHERE resource_kind='presentation-import'"); err != nil {
		t.Fatal(err)
	}
	actual, err = read()
	assertReceiptFault(t, actual, err, 410)
}

func TestRejectedArchivePublicationCanFinishOnce(t *testing.T) {
	s, db, _ := fixture(t)
	ctx := t.Context()
	parsed := parsedPackage(t)
	create := func() (Project, error) {
		return s.ImportAuthorized(ctx, "owner", "archive", parsed, false, allowImport)
	}
	if _, err := db.Exec("CREATE TRIGGER ignore_import BEFORE INSERT ON presentation_projects BEGIN SELECT RAISE(IGNORE); END"); err != nil {
		t.Fatal(err)
	}
	if _, err := create(); err == nil {
		t.Fatal("archive appeared published without a document")
	}
	if _, err := db.Exec("DROP TRIGGER ignore_import"); err != nil {
		t.Fatal(err)
	}
	got, err := create()
	if err != nil || got.ID == "" {
		t.Fatal("commit not recoverable", err)
	}
	again, err := create()
	if err != nil || again.ID != got.ID {
		t.Fatal("duplicated publication", err)
	}
}
