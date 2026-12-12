package httpapi

import (
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/storage"
)

func libraryBody(w http.ResponseWriter, r *http.Request, kind string, updating bool) (storage.LibraryBody, error) {
	var result storage.LibraryBody
	raw, err := jsonio.Decode[json.RawMessage](w, r, 49<<20)
	if err != nil {
		return result, err
	}
	name := "PresentationTemplate"
	if kind == "examples" {
		name = "PresentationExample"
		var fields map[string]json.RawMessage
		if err := json.Unmarshal(raw, &fields); err != nil {
			return result, err
		}
		doc, err := document.Normalize(fields["document"])
		if err != nil {
			return result, err
		}
		fields["document"], err = doc.JSON()
		if err != nil {
			return result, err
		}
		raw, err = json.Marshal(fields)
		if err != nil {
			return result, err
		}
	}
	if updating {
		name += "Put"
	} else {
		name += "In"
	}
	raw, err = document.NormalizeTransport(name, raw)
	if err != nil {
		return result, err
	}
	var transport struct {
		Title       string            `json:"title"`
		Description string            `json:"description"`
		Definition  json.RawMessage   `json:"definition"`
		Document    json.RawMessage   `json:"document"`
		Expected    *jsonio.Integer64 `json:"expected_revision"`
	}
	err = json.Unmarshal(raw, &transport)
	if err != nil {
		return result, fault.New(422, "validation_error", "模板或示例请求无效")
	}
	result = storage.LibraryBody{Title: transport.Title, Description: transport.Description, Definition: transport.Definition, Document: transport.Document}
	if transport.Expected != nil {
		value := int64(*transport.Expected)
		result.Expected = &value
	}
	return result, err
}
func (a Projects) installLibrary(mux *http.ServeMux) {
	mux.HandleFunc("POST /v1/presentation-workshop/library/import", handle(func(w http.ResponseWriter, r *http.Request) error {
		p, err := principal(r, true)
		if err != nil {
			return err
		}
		raw, err := jsonio.Decode[json.RawMessage](w, r, 49<<20)
		if err != nil {
			return err
		}
		raw, err = document.NormalizeTransport("TemplateBundleIn", raw)
		if err != nil {
			return err
		}
		var body struct {
			Template storage.LibraryBody `json:"template"`
			Example  storage.LibraryBody `json:"example"`
		}
		if err := json.Unmarshal(raw, &body); err != nil {
			return err
		}
		request := operation(r)
		w.Header().Set("X-FPL-Operation-ID", request)
		result, err := a.Store.ImportLibraryBundle(r.Context(), p.OwnerID, request, body.Template, body.Example)
		if err != nil {
			return err
		}
		jsonio.Write(w, 200, result)
		return nil
	}))
	for _, kind := range []string{"templates", "examples"} {
		base := "/v1/presentation-workshop/" + kind
		mux.HandleFunc("GET "+base, handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, false)
			if err != nil {
				return err
			}
			offset, err := integer(r, "offset", 0)
			if err != nil {
				return err
			}
			limit, err := integer(r, "limit", 24)
			if err != nil {
				return err
			}
			result, err := a.Store.LibraryList(r.Context(), p.OwnerID, kind, r.URL.Query().Get("query"), offset, limit)
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
		mux.HandleFunc("POST "+base, handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, true)
			if err != nil {
				return err
			}
			body, err := libraryBody(w, r, kind, false)
			if err != nil {
				return err
			}
			request := operation(r)
			w.Header().Set("X-FPL-Operation-ID", request)
			result, err := a.Store.LibraryWrite(r.Context(), p.OwnerID, kind, "", request, body)
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
		mux.HandleFunc("GET "+base+"/{item}", handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, false)
			if err != nil {
				return err
			}
			result, err := a.Store.LibraryGet(r.Context(), p.OwnerID, kind, r.PathValue("item"))
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
		mux.HandleFunc("PUT "+base+"/{item}", handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, true)
			if err != nil {
				return err
			}
			body, err := libraryBody(w, r, kind, true)
			if err != nil {
				return err
			}
			request := operation(r)
			w.Header().Set("X-FPL-Operation-ID", request)
			result, err := a.Store.LibraryWrite(r.Context(), p.OwnerID, kind, r.PathValue("item"), request, body)
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
		mux.HandleFunc("DELETE "+base+"/{item}", handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, true)
			if err != nil {
				return err
			}
			revision, err := strconv.ParseInt(r.URL.Query().Get("expected_revision"), 10, 64)
			if err != nil || revision < 0 {
				return fault.New(422, "validation_error", "需要有效的模板或示例修订版本")
			}
			request := operation(r)
			w.Header().Set("X-FPL-Operation-ID", request)
			if err := a.Store.LibraryDelete(r.Context(), p.OwnerID, kind, r.PathValue("item"), request, revision); err != nil {
				return err
			}
			jsonio.Write(w, 200, map[string]bool{"deleted": true})
			return nil
		}))
		mux.HandleFunc("POST "+base+"/{item}/documents", handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, true)
			if err != nil {
				return err
			}
			body, err := jsonio.Decode[struct {
				Title    string            `json:"title"`
				Expected *jsonio.Integer64 `json:"expected_revision"`
			}](w, r, 16384)
			if err != nil {
				return err
			}
			if body.Expected == nil || *body.Expected < 0 {
				return fault.New(422, "validation_error", "需要有效的模板或示例修订版本")
			}
			request, err := projectOperation(w, r)
			if err != nil {
				return err
			}
			result, err := a.Store.LibraryDocument(r.Context(), p.OwnerID, kind, r.PathValue("item"), request, body.Title, int64(*body.Expected), p.Refresh)
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
	}
}
