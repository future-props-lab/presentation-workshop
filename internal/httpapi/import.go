package httpapi

import (
	"encoding/base64"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/future-props-lab/fpl-kit/fault"
	"github.com/future-props-lab/fpl-kit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
)

func (a Projects) installImports(mux *http.ServeMux) {
	for _, preview := range []bool{false, true} {
		route := "POST /v1/presentation-workshop/imports"
		if preview {
			route += "/preview"
		}
		mux.HandleFunc(route, handle(func(w http.ResponseWriter, r *http.Request) error {
			p, err := principal(r, !preview)
			if err != nil {
				return err
			}
			r.Body = http.MaxBytesReader(w, r.Body, exchange.MaxBytes+(1<<20))
			if err := r.ParseMultipartForm(1 << 20); err != nil {
				return fault.New(413, "import_too_large", "文稿上传无效或超过 100 MiB")
			}
			defer r.MultipartForm.RemoveAll()
			if len(r.MultipartForm.File) != 1 || len(r.MultipartForm.File["upload"]) != 1 {
				return fault.New(422, "invalid_upload", "请选择一份文稿文件")
			}
			for key, values := range r.MultipartForm.Value {
				if preview || key != "allow_lossy" || len(values) != 1 {
					return fault.New(422, "validation_error", "导入字段无效")
				}
			}
			allowLossy := false
			if value := r.FormValue("allow_lossy"); value != "" {
				allowLossy, err = strconv.ParseBool(value)
				if err != nil {
					return fault.New(422, "validation_error", "转换确认值无效")
				}
			}
			input, header, err := r.FormFile("upload")
			if err != nil {
				return fault.New(422, "invalid_upload", "文稿文件不可用")
			}
			defer input.Close()
			content, err := io.ReadAll(io.LimitReader(input, exchange.MaxBytes+1))
			if err != nil {
				return err
			}
			if len(content) > exchange.MaxBytes {
				return fault.New(413, "import_too_large", "导入文件不能超过 100 MiB")
			}
			var parsed exchange.Parsed
			if strings.ToLower(filepath.Ext(header.Filename)) == ".pptx" {
				parsed, err = a.Codec.Decode(r.Context(), header.Filename, content)
			} else {
				parsed, err = exchange.Native(header.Filename, content)
			}
			if err != nil {
				return err
			}
			if err := p.Refresh(r.Context()); err != nil {
				return err
			}
			if preview {
				if err := a.Store.ValidateImportPreview(r.Context(), p.OwnerID, parsed); err != nil {
					return err
				}
				previews := map[string]string{}
				for id, file := range parsed.Assets {
					switch file.MIME {
					case "image/png", "image/jpeg", "image/webp", "image/gif", "image/svg+xml":
						previews[id] = "data:" + file.MIME + ";base64," + base64.StdEncoding.EncodeToString(file.Content)
					}
				}
				jsonio.Write(w, 200, map[string]any{"title": parsed.Title, "document": parsed.Document, "issues": parsed.Issues, "preview_assets": previews})
				return nil
			}
			request := operation(r)
			w.Header().Set("X-FPL-Operation-ID", request)
			result, err := a.Store.ImportAuthorized(r.Context(), p.OwnerID, request, parsed, allowLossy, func() error { return p.Refresh(r.Context()) })
			if err != nil {
				return err
			}
			jsonio.Write(w, 200, result)
			return nil
		}))
	}
}
