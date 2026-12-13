package httpapi

import (
	"bytes"
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/core-client"
	"github.com/future-props-lab/fpl-core/packages/go/protocol"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
	"github.com/future-props-lab/presentation-workshop/internal/usecase/transfer"
)

type authority struct {
	checks, revokeAt, unavailableAt int
	blocked                         atomic.Bool
}

func (*authority) ApplicationID() string { return "dsh-presentation-workshop" }
func (*authority) Exchange(context.Context, string) (client.Credentials, error) {
	return client.Credentials{Token: "synthetic-session"}, nil
}
func (*authority) Revoke(context.Context, string) error { return nil }
func (*authority) Directory(_ context.Context, owner string, ids, names []string) (client.Directory, error) {
	return client.Directory{Caller: client.DirectoryCaller{DirectoryAccount: client.DirectoryAccount{ID: owner, Active: true}, PlatformRole: "user"}, Profiles: []client.DirectoryAccount{}}, nil
}
func (a *authority) Introspect(context.Context, string) (client.Session, error) {
	a.checks++
	if a.checks == a.unavailableAt {
		return client.Session{}, &client.Error{Status: 503}
	}
	if a.blocked.Load() || a.checks == a.revokeAt {
		return client.Session{}, &client.Error{Status: 401, Code: "unauthorized", Detail: "revoked"}
	}
	hash := sha256.Sum256([]byte("synthetic-session"))
	return client.Session{ID: hex.EncodeToString(hash[:]), Account: protocol.Account{ID: "canonical", Role: "user", Active: true}, Expires: time.Now().Add(time.Hour).Unix()}, nil
}
func projectSession(t *testing.T) (*sql.DB, *sql.DB, *authority, func(string, string, string, string) *httptest.ResponseRecorder) {
	t.Helper()
	auth := &authority{}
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
	t.Cleanup(func() { db.Close() })
	filesDB, err := schema.Open(ctx, root, "assets")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { filesDB.Close() })
	files, err := assets.New(ctx, filesDB, filepath.Join(root, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := retention.New(db, files, "presentation_reference_mutations", "presentation")
	if err != nil {
		t.Fatal(err)
	}
	api := http.NewServeMux()
	store := storage.New(db, files, refs)
	(Projects{Store: store, Transfer: transfer.New(store, nil)}).Install(api)
	host, err := apphost.New(apphost.Config{Origin: "http://127.0.0.1:9364", CoreOrigin: "http://127.0.0.1:19310", Core: auth, SessionSecret: []byte(strings.Repeat("s", 32)), OwnerAliases: map[string]string{"canonical": "legacy-owner"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := host.Handler(api)
	cookies := []*http.Cookie{}
	csrf := ""
	call := func(method, path, body, operation string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:9364"+path, strings.NewReader(body))
		if path == "/v1/presentation-workshop/imports" {
			var data bytes.Buffer
			form := multipart.NewWriter(&data)
			file, err := form.CreateFormFile("upload", "synthetic.json")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := file.Write([]byte(body)); err != nil {
				t.Fatal(err)
			}
			if err := form.Close(); err != nil {
				t.Fatal(err)
			}
			r = httptest.NewRequest(method, "http://127.0.0.1:9364"+path, &data)
			r.Header.Set("Content-Type", form.FormDataContentType())
		}
		r.Header.Set("Origin", "http://127.0.0.1:9364")
		r.Header.Set("X-CSRF-Token", csrf)
		r.Header.Set("X-FPL-Operation-ID", operation)
		for _, cookie := range cookies {
			r.AddCookie(cookie)
		}
		w := httptest.NewRecorder()
		handler.ServeHTTP(w, r)
		return w
	}
	if w := call("GET", "/v1/presentation-workshop/projects", "", ""); w.Code != 401 {
		t.Fatal("anonymous project list", w.Code)
	}
	login := call("POST", "/v1/app/login", "{}", "")
	state := login.Result().Cookies()[0]
	cookies = append(cookies, state)
	session := call("POST", "/v1/app/session", `{"ticket":"synthetic-code","state":"`+state.Value+`"}`, "")
	if session.Code != 200 {
		t.Fatal(session.Code)
	}
	for _, cookie := range session.Result().Cookies() {
		if cookie.MaxAge >= 0 {
			cookies = append(cookies, cookie)
		}
		if strings.HasSuffix(cookie.Name, "_csrf") {
			csrf = cookie.Value
		}
	}
	return db, filesDB, auth, call
}

const createInput = `{"title":"Synthetic","document":{"version":3,"width":1280,"height":720,"slides":[{"id":"slide","background":"#FFFFFF","notes":"","elements":[]}]}}`

func TestPresentationHTTPUsesCoreIdentityAndDurableProjectTransactions(t *testing.T) {
	_, _, auth, call := projectSession(t)
	const input = createInput
	const base = "/v1/presentation-workshop/projects"
	created := call("POST", base, input, "create-once")
	if created.Code != 200 {
		t.Fatal(created.Code, created.Body.String())
	}
	var project storage.Project
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	replay := call("POST", base, input, "create-once")
	if replay.Code != 200 || replay.Body.String() != created.Body.String() {
		t.Fatal("create replay differs", replay.Code)
	}
	for _, invalid := range []string{"", "  ", strings.Repeat("x", 65)} {
		if w := call("POST", base, input, invalid); w.Code != 422 {
			t.Fatal("invalid creation ID accepted", w.Code)
		}
	}
	path := base + "/" + project.ID
	for _, endpoint := range []string{base, path} {
		// The request starts authorized. Fail only the check before returning data.
		auth.revokeAt = auth.checks + 2
		revoked := call("GET", endpoint, "", "")
		auth.revokeAt = 0
		auth.unavailableAt = auth.checks + 2
		unavailable := call("GET", endpoint, "", "")
		auth.unavailableAt = 0
		if revoked.Code != 401 || unavailable.Code != 503 ||
			strings.Contains(revoked.Body.String(), project.Title) || strings.Contains(unavailable.Body.String(), project.Title) {
			t.Errorf("GET %s returned project data or an incorrect status: revoked=%d unavailable=%d", endpoint, revoked.Code, unavailable.Code)
		}
		if ok := call("GET", endpoint, "", ""); ok.Code != 200 || !strings.Contains(ok.Body.String(), project.ID) {
			t.Errorf("authorized GET %s failed: %d", endpoint, ok.Code)
		}
	}
	edited := call("POST", path+"/operations", `{"expected_revision":0,"request_id":"edit-once","operations":[{"entity":"slide","action":"update","id":"slide","value":{"notes":"native edit"}}]}`, "")
	if edited.Code != 200 {
		t.Fatal(edited.Code, edited.Body.String())
	}
	stale := call("PUT", path, strings.TrimSuffix(input, "}")+`,"expected_revision":0}`, "stale")
	if stale.Code != 409 || !strings.Contains(stale.Body.String(), "native edit") {
		t.Fatal("conflict lost current scene", stale.Code, stale.Body.String())
	}
	deleted := call("DELETE", path+"?expected_revision=1", "", "delete-once")
	if deleted.Code != 200 {
		t.Fatal(deleted.Code, deleted.Body.String())
	}
	if w := call("GET", path, "", ""); w.Code != 404 {
		t.Fatal("deleted project accessible", w.Code)
	}
}

func TestProjectCreateGuards(t *testing.T) {
	db, filesDB, auth, call := projectSession(t)
	const path = "/v1/presentation-workshop/projects"
	create := func(id string) int { return call("POST", path, createInput, id).Code }
	count := func() int {
		t.Helper()
		var n int
		if err := db.QueryRow("SELECT count(*) FROM presentation_projects WHERE title='Synthetic'").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}

	assertNoPrepared := func(t *testing.T) {
		t.Helper()
		var n int
		if err := filesDB.QueryRow("SELECT count(*) FROM asset_reference_intents WHERE state='prepared'").Scan(&n); err != nil || n != 0 {
			t.Fatalf("pending reference intents %d: %v", n, err)
		}
	}
	// Pin the single SQLite connection until the authenticated request is waiting.
	t.Run("waiting-for-write", func(t *testing.T) {
		n := count()
		waits := db.Stats().WaitCount
		tx, err := db.Begin()
		if err != nil {
			t.Fatal(err)
		}
		defer tx.Rollback()
		done := make(chan int, 1)
		go func() { done <- create("blocked") }()
		deadline := time.Now().Add(3 * time.Second)
		for db.Stats().WaitCount == waits {
			if time.Now().After(deadline) {
				tx.Rollback()
				t.Fatal("request did not wait", <-done)
			}
			time.Sleep(time.Millisecond)
		}
		auth.blocked.Store(true)
		if err := tx.Rollback(); err != nil {
			t.Fatal(err)
		}
		status := <-done
		auth.blocked.Store(false)
		if status != 401 || count() != n {
			t.Fatalf("status %d; inserted %d", status, count()-n)
		}
		assertNoPrepared(t)
	})
	for i, key := range []string{"before-reserve", "before-write", "before-commit"} {
		t.Run(key, func(t *testing.T) {
			n := count()
			auth.revokeAt = auth.checks + 2 + i
			status := create(key)
			auth.revokeAt = 0
			if status != 401 || count() != n {
				t.Fatalf("status %d; inserted %d", status, count()-n)
			}
			assertNoPrepared(t)
			if status = create(key); status != 200 || count() != n+1 {
				t.Fatalf("retry %d; inserted %d", status, count()-n)
			}
		})
	}
	for _, table := range []string{"presentation_projects"} {
		t.Run("ignore_"+table, func(t *testing.T) {
			n := count()
			if _, err := db.Exec("CREATE TRIGGER ignore_insert BEFORE INSERT ON " + table + " BEGIN SELECT RAISE(IGNORE); END"); err != nil {
				t.Fatal(err)
			}
			status := create(table)
			if _, err := db.Exec("DROP TRIGGER ignore_insert"); err != nil {
				t.Fatal(err)
			}
			if status != 503 || count() != n {
				t.Fatalf("status %d; inserted %d", status, count()-n)
			}
			assertNoPrepared(t)
			if status = create(table); status != 200 || count() != n+1 {
				t.Fatalf("retry %d; inserted %d", status, count()-n)
			}
		})
	}
	created := call("POST", path, createInput, "receipt")
	if created.Code != 200 {
		t.Fatal(created.Code, created.Body.String())
	}
	var saved struct{ ID string }
	if err := json.Unmarshal(created.Body.Bytes(), &saved); err != nil || saved.ID == "" {
		t.Fatal(err)
	}
	auth.revokeAt = auth.checks + 2
	if status := create("receipt"); status != 401 {
		t.Error("revoked replay", status)
	}
	auth.revokeAt = 0
	if w := call("DELETE", path+"/"+saved.ID+"?expected_revision=0", "", "delete"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	for range 2 {
		if w := call("POST", path, createInput, "receipt"); w.Code != 410 || !strings.Contains(w.Body.String(), "operation_result_erased") {
			t.Error("deleted replay", w.Code, w.Body.String())
		}
	}
	if w := call("POST", path, strings.Replace(createInput, "Synthetic", "Other", 1), "receipt"); w.Code != 409 {
		t.Error("conflicting replay", w.Code)
	}

	var result string
	if err := db.QueryRow("SELECT result FROM project_operation_receipts WHERE request_id='receipt'").Scan(&result); err != nil || strings.Contains(result, "Synthetic") {
		t.Fatal("deleted payload was retained", err)
	}
	// Earlier versions retained full creation receipts after hard deletion.
	if _, err := db.Exec("UPDATE project_operation_receipts SET result=? WHERE request_id='receipt'", created.Body.String()); err != nil {
		t.Fatal(err)
	}
	if status := create("receipt"); status != 410 {
		t.Error("legacy deleted replay", status)
	}
	if status := create("corrupt"); status != 200 {
		t.Fatal(status)
	}
	updated, err := db.Exec(`UPDATE project_operation_receipts SET result=json_set(result,'$.id','wrong') WHERE request_id='corrupt'`)
	if err != nil {
		t.Fatal(err)
	}
	if n, err := updated.RowsAffected(); err != nil || n != 1 {
		t.Fatal(n, err)
	}
	if status := create("corrupt"); status != 503 {
		t.Error("corrupt receipt", status)
	}
}

func TestDerivedProjectCreationRechecksCurrentSession(t *testing.T) {
	const base = "/v1/presentation-workshop/"
	for _, source := range []string{"templates", "examples", "imports"} {
		t.Run(source, func(t *testing.T) {
			db, _, auth, call := projectSession(t)
			path, body := base+source, createInput
			// Import performs an extra authorization at the transfer boundary.
			checks := 2
			if source == "imports" {
				checks++
			} else {
				seed := createInput
				if source == "templates" {
					seed = `{"title":"Template","definition":{}}`
				}
				w := call("POST", path, seed, "source")
				var src struct{ ID string }
				if w.Code != 200 || json.Unmarshal(w.Body.Bytes(), &src) != nil || src.ID == "" {
					t.Fatal(w.Code, w.Body.String())
				}
				path += "/" + src.ID + "/documents"
				body = `{"title":"Derived","expected_revision":0}`
			}
			create := func() *httptest.ResponseRecorder { return call("POST", path, body, "derived") }
			count := func() int {
				var n int
				if err := db.QueryRow("SELECT count(*) FROM presentation_projects").Scan(&n); err != nil {
					t.Fatal(err)
				}
				return n
			}
			auth.revokeAt = auth.checks + checks + 2
			denied := create()
			auth.revokeAt = 0
			if denied.Code != 401 || count() != 0 {
				t.Errorf("late revocation returned %d, inserted %d", denied.Code, count())
			}
			first := create()
			if first.Code != 200 || count() != 1 {
				t.Fatal(first.Code, first.Body.String())
			}
			auth.revokeAt = auth.checks + checks
			denied = create()
			auth.revokeAt = 0
			if denied.Code != 401 || count() != 1 {
				t.Error("revoked replay", denied.Code, count())
			}
			if w := create(); w.Code != 200 || w.Body.String() != first.Body.String() || count() != 1 {
				t.Fatal("authorized replay", w.Code, count())
			}
			var project storage.Project
			if err := json.Unmarshal(first.Body.Bytes(), &project); err != nil {
				t.Fatal(err)
			}
			if w := call("DELETE", base+"projects/"+project.ID+"?expected_revision=0", "", "remove"); w.Code != 200 {
				t.Fatal(w.Code)
			}
			if w := create(); w.Code != 410 || count() != 0 {
				t.Fatal("deleted source replay", w.Code, count())
			}
		})
	}
}

func TestDocumentWritesRejectRetiredSession(t *testing.T) {
	for _, method := range []string{"PUT", "DELETE", "POST"} {
		t.Run(method, func(t *testing.T) {
			db, _, auth, call := projectSession(t)
			const base = "/v1/presentation-workshop/projects"
			var project storage.Project
			created := call("POST", base, createInput, "create")
			if created.Code != 200 || json.Unmarshal(created.Body.Bytes(), &project) != nil {
				t.Fatal(created.Code)
			}
			path := base + "/" + project.ID
			body := strings.TrimSuffix(createInput, "}") + `,"expected_revision":0}`
			if method == "DELETE" {
				path += "?expected_revision=0"
				body = ""
			}
			if method == "POST" {
				path += "/operations"
				body = `{"expected_revision":0,"request_id":"edit","operations":[{"entity":"slide","action":"update","id":"slide","value":{"notes":"changed"}}]}`
			}
			write := func(key string) int { return call(method, path, body, key).Code }
			if method != "POST" && write("  ") != 422 {
				t.Fatal("accepted blank explicit operation")
			}
			auth.revokeAt = auth.checks + 4
			if status := write("change"); status != 401 {
				t.Fatalf("revoked before commit %d", status)
			}
			var revision int
			if err := db.QueryRow("SELECT revision FROM presentation_projects WHERE id=?", project.ID).Scan(&revision); err != nil || revision != 0 {
				t.Fatal("revoked mutation persisted", revision, err)
			}
			auth.revokeAt = 0
			if status := write("change"); status != 200 {
				t.Fatalf("retry status %d", status)
			}
			auth.revokeAt = auth.checks + 2
			if status := write("change"); status != 401 {
				t.Fatalf("revoked replay %d", status)
			}
			auth.revokeAt = 0
			if status := write("change"); status != 200 {
				t.Fatalf("authorized replay %d", status)
			}
		})
	}
}
