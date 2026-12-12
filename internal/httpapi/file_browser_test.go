package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
)

func TestFileProjectReferencesOnlyExposeCurrentOwnersAssetIDs(t *testing.T) {
	db, _, auth, call := projectSession(t)
	const projects = "/v1/presentation-workshop/projects"
	created := call("POST", projects, createInput, "references-create")
	var project storage.Project
	if created.Code != 200 || json.Unmarshal(created.Body.Bytes(), &project) != nil || project.ID == "" {
		t.Fatal(created.Code, created.Body.String())
	}
	// Seed saved reference fields without uploading files. The browser must use
	// the live document, never the original empty creation receipt.
	const body = `{"version":3,"width":1280,"height":720,"slides":[{"id":"private-slide","background":"#FFFFFF","notes":"private-notes","elements":[],
 "image_asset_id":"shared-image","reference":{"asset_id":"archive"},"background_style":{"type":"image","asset_id":"shared-image"}}]}`
	if _, err := db.Exec("UPDATE presentation_projects SET document=? WHERE id=?", body, project.ID); err != nil {
		t.Fatal(err)
	}

	api := http.NewServeMux()
	(FileBrowser{Store: storage.New(db, nil, nil)}).Install(api)
	get := func(owner string, want int) {
		t.Helper()
		const origin = "http://127.0.0.1:9364"
		host, err := apphost.New(apphost.Config{
			Origin: origin, CoreOrigin: "http://127.0.0.1:19310", Core: auth,
			SessionSecret: []byte(strings.Repeat("s", 32)),
			OwnerAliases:  map[string]string{"canonical": owner},
		})
		if err != nil {
			t.Fatal(err)
		}
		req := httptest.NewRequest(http.MethodGet, origin+"/v1/app/file-projects/"+project.ID+"/references", nil)
		req.AddCookie(&http.Cookie{Name: "dsh_presentation_workshop_session", Value: "synthetic-session"})
		w := httptest.NewRecorder()
		host.Handler(api).ServeHTTP(w, req)
		if w.Code != want {
			t.Fatalf("owner %q: got %d, want %d: %s", owner, w.Code, want, w.Body.String())
		}
		if want != http.StatusOK {
			for _, secret := range []string{"private-notes", "private-slide", "archive", "shared-image"} {
				if strings.Contains(w.Body.String(), secret) {
					t.Fatalf("private field in %d response: %s", w.Code, w.Body.String())
				}
			}
			return
		}
		var result map[string][]string
		if err := json.Unmarshal(w.Body.Bytes(), &result); err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(result, map[string][]string{"asset_ids": {"archive", "shared-image"}}) {
			t.Fatalf("unexpected reference payload: %s", w.Body.String())
		}
	}
	get("legacy-owner", 200)
	get("other-owner", 404)
	auth.revokeAt = auth.checks + 2 // revoke at the refresh after reading the document
	get("legacy-owner", 401)
	if w := call("DELETE", projects+"/"+project.ID+"?expected_revision=0", "", "references-delete"); w.Code != 200 {
		t.Fatal(w.Code, w.Body.String())
	}
	get("legacy-owner", 404)
}
