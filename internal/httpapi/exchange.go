package httpapi

import (
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"net/http"
)

func (a Projects) installExchange(mux *http.ServeMux) {
	a.installImports(mux)
	for _, suffix := range []string{"/export", "/export/preview", "/export/{format}"} {
		mux.HandleFunc("POST /v1/presentation-workshop/projects/{project}"+suffix, handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, false)
			if err != nil {
				return err
			}
			body, err := jsonio.Decode[struct {
				Expected *jsonio.Integer64 `json:"expected_revision"`
			}](w, r, 16384)
			if err != nil {
				return err
			}
			if body.Expected == nil || *body.Expected < 0 {
				return fault.New(422, "validation_error", "需要有效的文稿修订版本")
			}
			if suffix == "/export/preview" {
				result, err := a.Transfer.ExportPreview(r.Context(), p.OwnerID, r.PathValue("project"), int64(*body.Expected), p.Refresh)
				if err != nil {
					return err
				}
				jsonio.Write(w, 200, result)
				return nil
			}
			format := r.PathValue("format")
			if suffix == "/export" {
				format = "pptx"
			} else if format != "json" && format != "fplppt" {
				return fault.New(422, "unsupported_format", "导出格式无效")
			}
			raw, mime, err := a.Transfer.Export(r.Context(), p.OwnerID, r.PathValue("project"), int64(*body.Expected), format, p.Refresh)
			if err != nil {
				return err
			}
			w.Header().Set("Content-Type", mime)
			w.Header().Set("Cache-Control", "no-store")
			w.Header().Set("Content-Disposition", `attachment; filename="presentation.`+format+`"`)
			w.WriteHeader(200)
			_, err = w.Write(raw)
			return err
		}))
	}
}
