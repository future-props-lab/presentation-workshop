package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/core-client"
	"github.com/future-props-lab/fpl-core/packages/go/protocol"
	"github.com/future-props-lab/presentation-workshop/internal/schema"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
)

type authority struct{}

func (authority) ApplicationID() string { return "dsh-presentation-workshop" }
func (authority) Exchange(context.Context, string) (client.Credentials, error) {
	return client.Credentials{Token: "synthetic-session"}, nil
}
func (authority) Revoke(context.Context, string) error { return nil }
func (authority) Directory(_ context.Context, owner string, ids, names []string) (client.Directory, error) {
	return client.Directory{Caller: client.DirectoryCaller{DirectoryAccount: client.DirectoryAccount{ID: owner, Active: true}, PlatformRole: "user"}, Profiles: []client.DirectoryAccount{}}, nil
}
func (authority) Introspect(context.Context, string) (client.Session, error) {
	hash := sha256.Sum256([]byte("synthetic-session"))
	return client.Session{ID: hex.EncodeToString(hash[:]), Account: protocol.Account{ID: "canonical", Role: "user", Active: true}, Expires: time.Now().Add(time.Hour).Unix()}, nil
}
func TestPresentationHTTPUsesCoreIdentityAndDurableProjectTransactions(t *testing.T) {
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
	defer db.Close()
	filesDB, err := schema.Open(ctx, root, "assets")
	if err != nil {
		t.Fatal(err)
	}
	defer filesDB.Close()
	files, err := assets.New(ctx, filesDB, filepath.Join(root, "assets"))
	if err != nil {
		t.Fatal(err)
	}
	refs, err := retention.New(db, files, "presentation_reference_mutations", "presentation")
	if err != nil {
		t.Fatal(err)
	}
	api := http.NewServeMux()
	(Projects{Store: storage.New(db, files, refs)}).Install(api)
	host, err := apphost.New(apphost.Config{Origin: "http://127.0.0.1:9364", CoreOrigin: "http://127.0.0.1:19310", Core: authority{}, SessionSecret: []byte(strings.Repeat("s", 32)), OwnerAliases: map[string]string{"canonical": "legacy-owner"}})
	if err != nil {
		t.Fatal(err)
	}
	handler := host.Handler(api)
	cookies := []*http.Cookie{}
	csrf := ""
	call := func(method, path, body, operation string) *httptest.ResponseRecorder {
		r := httptest.NewRequest(method, "http://127.0.0.1:9364"+path, strings.NewReader(body))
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
	const input = `{"title":"Synthetic","document":{"version":3,"width":1280,"height":720,"slides":[{"id":"slide","background":"#FFFFFF","notes":"","elements":[]}]}}`
	created := call("POST", "/v1/presentation-workshop/projects", input, "create-once")
	if created.Code != 200 {
		t.Fatal(created.Code, created.Body.String())
	}
	var project storage.Project
	if err := json.Unmarshal(created.Body.Bytes(), &project); err != nil {
		t.Fatal(err)
	}
	replay := call("POST", "/v1/presentation-workshop/projects", input, "create-once")
	if replay.Code != 200 || replay.Body.String() != created.Body.String() {
		t.Fatal("create replay differs", replay.Code)
	}
	listed := call("GET", "/v1/presentation-workshop/projects", "", "")
	if listed.Code != 200 || !strings.Contains(listed.Body.String(), project.ID) {
		t.Fatal("native card list failed", listed.Code, listed.Body.String())
	}
	path := "/v1/presentation-workshop/projects/" + project.ID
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
