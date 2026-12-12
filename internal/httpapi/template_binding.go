package httpapi

import (
	"encoding/json"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"net/http"
)

func (a Projects) installTemplateBinding(mux *http.ServeMux) {
	for _, action := range []string{"preview", "apply"} {
		mux.HandleFunc("POST /v1/presentation-workshop/projects/{project}/template/"+action, handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, true)
			if err != nil {
				return err
			}
			raw, err := jsonio.Decode[json.RawMessage](w, r, 2<<20)
			if err != nil {
				return err
			}
			body, err := document.ParseTemplateChange(raw, action == "apply")
			if err != nil {
				return err
			}
			if action == "preview" {
				result, err := a.Store.PreviewTemplate(r.Context(), p.OwnerID, r.PathValue("project"), body)
				if err != nil {
					return err
				}
				jsonio.Write(w, 200, result)
			} else {
				operationID, err := projectOperation(w, r)
				if err != nil {
					return err
				}
				result, err := a.Store.ApplyTemplate(r.Context(), p.OwnerID, r.PathValue("project"), operationID, body, p.Refresh)
				if err != nil {
					return err
				}
				jsonio.Write(w, 200, result)
			}
			return nil
		}))
	}
}
