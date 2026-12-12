package httpapi

import (
	"encoding/json"
	"net/http"
	"slices"
	"strconv"

	"github.com/future-props-lab/fpl-core/packages/go/apphost"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
	"github.com/future-props-lab/presentation-workshop/internal/usecase/transfer"
	"github.com/google/uuid"
)

type Projects struct {
	Store    *storage.Store
	Transfer *transfer.Service
}

func handle(next func(http.ResponseWriter, *http.Request) error) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := next(w, r); err != nil {
			fault.WriteProblem(w, r, err)
		}
	}
}
func principal(r *http.Request, writing bool) (apphost.Principal, error) {
	p, err := apphost.Current(r.Context())
	if err != nil {
		return p, err
	}
	if !slices.Contains(p.Actor.Scopes, "studio:private_read") || (writing && !slices.Contains(p.Actor.Scopes, "studio:write")) {
		return p, fault.New(403, "forbidden", "当前授权不能操作此文稿")
	}
	return p, nil
}
func projectOperation(w http.ResponseWriter, r *http.Request) (string, error) {
	id, err := operations.ProjectRequestID(r.Header)
	if err != nil {
		return "", err
	}
	if id == "" {
		id = uuid.NewString()
	}
	w.Header().Set("X-FPL-Operation-ID", id)
	return id, nil
}

func operation(r *http.Request) string {
	if id := r.Header.Get("X-FPL-Operation-ID"); id != "" {
		return id
	}
	return uuid.NewString()
}
func integer(r *http.Request, key string, fallback int) (int, error) {
	value := r.URL.Query().Get(key)
	if value == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, fault.New(422, "validation_error", "分页参数无效")
	}
	return n, nil
}
func (a Projects) Install(mux *http.ServeMux) {
	a.installLibrary(mux)
	a.installTemplateBinding(mux)
	a.installExchange(mux)
	const base = "/v1/presentation-workshop/projects"
	mux.HandleFunc("GET "+base, handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, false)
		if err != nil {
			return err
		}
		offset, err := integer(r, "offset", 0)
		if err != nil {
			return err
		}
		limit, err := integer(r, "limit", 30)
		if err != nil {
			return err
		}
		out, err := a.Store.List(r.Context(), p.OwnerID, r.URL.Query().Get("query"), offset, limit)
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, out)
		return nil
	}))
	mux.HandleFunc("POST "+base, handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, true)
		if err != nil {
			return err
		}
		in, err := jsonio.Decode[struct {
			Title    string          `json:"title"`
			Document json.RawMessage `json:"document"`
		}](w, r, 49<<20)
		if err != nil {
			return err
		}
		id, err := projectOperation(w, r)
		if err != nil {
			return err
		}
		out, err := a.Store.Create(r.Context(), p.OwnerID, id, in.Title, in.Document, p.Refresh)
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, out)
		return nil
	}))
	mux.HandleFunc("GET "+base+"/{project}", handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, false)
		if err != nil {
			return err
		}
		out, err := a.Store.Get(r.Context(), p.OwnerID, r.PathValue("project"))
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, out)
		return nil
	}))
	mux.HandleFunc("PUT "+base+"/{project}", handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, true)
		if err != nil {
			return err
		}
		in, err := jsonio.Decode[struct {
			Title    string            `json:"title"`
			Document json.RawMessage   `json:"document"`
			Expected *jsonio.Integer64 `json:"expected_revision"`
		}](w, r, 49<<20)
		if err != nil {
			return err
		}
		if in.Expected == nil {
			return fault.New(422, "validation_error", "需要文稿修订版本")
		}
		id, err := projectOperation(w, r)
		if err != nil {
			return err
		}
		out, err := a.Store.Put(r.Context(), p.OwnerID, r.PathValue("project"), id, in.Title, int64(*in.Expected), in.Document, p.Refresh)
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, out)
		return nil
	}))
	mux.HandleFunc("POST "+base+"/{project}/operations", handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, true)
		if err != nil {
			return err
		}
		raw, err := jsonio.Decode[json.RawMessage](w, r, 49<<20)
		if err != nil {
			return err
		}
		batch, err := document.ParseBatch(raw)
		if err != nil {
			return err
		}
		out, err := a.Store.Edit(r.Context(), p.OwnerID, r.PathValue("project"), batch, p.Refresh)
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, out)
		return nil
	}))
	mux.HandleFunc("DELETE "+base+"/{project}", handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, true)
		if err != nil {
			return err
		}
		expected, err := strconv.ParseInt(r.URL.Query().Get("expected_revision"), 10, 64)
		if err != nil || expected < 0 {
			return fault.New(422, "validation_error", "需要有效的文稿修订版本")
		}
		id, err := projectOperation(w, r)
		if err != nil {
			return err
		}
		if err := a.Store.Delete(r.Context(), p.OwnerID, r.PathValue("project"), id, expected, p.Refresh); err != nil {
			return err
		}
		jsonio.Write(w, 200, map[string]bool{"deleted": true})
		return nil
	}))
}
