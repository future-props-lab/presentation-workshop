package transfer

import (
	"context"
	"path/filepath"
	"strings"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
	"github.com/future-props-lab/presentation-workshop/internal/model"
)

func unavailable() error {
	return fault.New(503, "storage_unavailable", "演示文稿存储尚未连接")
}
func refresh(ctx context.Context, authorize Authorize) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if authorize == nil {
		return fault.New(503, "core_identity_unavailable", "文稿传输缺少当前账号授权")
	}
	check, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	return authorize(check)
}

// DecodeImport only interprets a private bounded input. It performs no write,
// source discovery, account lookup or task dispatch.
func (s *Service) DecodeImport(ctx context.Context, filename string, content []byte) (exchange.Parsed, error) {
	if err := ctx.Err(); err != nil {
		return exchange.Parsed{}, err
	}
	if len(content) > exchange.MaxBytes {
		return exchange.Parsed{}, fault.New(413, "import_too_large", "导入文件不能超过 100 MiB")
	}
	if strings.EqualFold(filepath.Ext(filename), ".pptx") {
		if s == nil || s.codec == nil {
			return exchange.Parsed{}, fault.New(503, "codec_unavailable", "文稿专用编解码引擎尚未配置")
		}
		return s.codec.Decode(ctx, filename, content)
	}
	return exchange.Native(filename, content)
}
func (s *Service) PreviewImport(ctx context.Context, owner string, parsed exchange.Parsed, authorize Authorize) error {
	if s == nil || s.repository == nil {
		return unavailable()
	}
	if err := refresh(ctx, authorize); err != nil {
		return err
	}
	if err := s.repository.ValidateImportPreview(ctx, owner, parsed); err != nil {
		return err
	}
	return refresh(ctx, authorize)
}
func (s *Service) Import(ctx context.Context, owner, request string, parsed exchange.Parsed, allowLossy bool, authorize Authorize) (model.Project, error) {
	if s == nil || s.repository == nil {
		return model.Project{}, unavailable()
	}
	if err := refresh(ctx, authorize); err != nil {
		return model.Project{}, err
	}
	return s.repository.ImportAuthorized(ctx, owner, request, parsed, allowLossy, func() error { return refresh(ctx, authorize) })
}
func (s *Service) ExportPreview(ctx context.Context, owner, project string, revision int64, authorize Authorize) (map[string]any, error) {
	if s == nil || s.repository == nil {
		return nil, unavailable()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	_, doc, err := s.repository.Snapshot(ctx, owner, project, revision)
	if err != nil {
		return nil, err
	}
	issues, err := doc.ExportIssues()
	if err != nil {
		return nil, err
	}
	if err := refresh(ctx, authorize); err != nil {
		return nil, err
	}
	return map[string]any{"revision": revision, "issues": issues}, nil
}
func (s *Service) Export(ctx context.Context, owner, project string, revision int64, format string, authorize Authorize) ([]byte, string, error) {
	if s == nil || s.repository == nil {
		return nil, "", unavailable()
	}
	if err := ctx.Err(); err != nil {
		return nil, "", err
	}
	row, doc, err := s.repository.Snapshot(ctx, owner, project, revision)
	if err != nil {
		return nil, "", err
	}
	var raw []byte
	var mime string
	switch format {
	case "json":
		raw, err = jsonio.Bytes(map[string]any{"title": row.Title, "document": doc.Value})
		mime = "application/json"
	case "fplppt":
		files, readErr := s.repository.CollectExportAssets(ctx, owner, doc, nil)
		if readErr != nil {
			return nil, "", readErr
		}
		raw, err = exchange.Package(row.Title, doc, files)
		mime = "application/zip"
	case "pptx":
		expanded, issues, resolveErr := doc.Resolve()
		if resolveErr != nil {
			return nil, "", resolveErr
		}
		for _, issue := range issues {
			if issue.Code == "toc_overflow" {
				return nil, "", fault.New(422, "toc_overflow", "目录未完全展示，请先添加目录续页")
			}
		}
		if s.codec == nil {
			return nil, "", fault.New(503, "codec_unavailable", "文稿专用编解码引擎尚未配置")
		}
		files, readErr := s.repository.CollectExportAssets(ctx, owner, doc, expanded.RenderedAssetIDs())
		if readErr != nil {
			return nil, "", readErr
		}
		raw, err = s.codec.Encode(ctx, expanded, files)
		mime = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
	default:
		return nil, "", fault.New(422, "unsupported_format", "导出格式无效")
	}
	if err != nil {
		return nil, "", err
	}
	if err := refresh(ctx, authorize); err != nil {
		return nil, "", err
	}
	return raw, mime, nil
}
