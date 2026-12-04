package storage

import (
	"context"
	"io"

	"github.com/future-props-lab/fpl-kit/fault"
	"github.com/future-props-lab/fpl-kit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
)

func (s *Store) Snapshot(ctx context.Context, owner, id string, revision int64) (Project, document.Document, error) {
	project, doc, err := load(ctx, s.db, owner, id)
	if err != nil {
		return project, doc, err
	}
	if revision < 0 {
		return project, doc, fault.New(422, "validation_error", "需要有效的文稿修订版本")
	}
	if project.Revision != revision {
		return project, doc, fault.Revision(revision, project.Revision, project)
	}
	return project, doc, nil
}
func (s *Store) ExportPreview(ctx context.Context, owner, id string, revision int64) (map[string]any, error) {
	_, doc, err := s.Snapshot(ctx, owner, id, revision)
	if err != nil {
		return nil, err
	}
	issues, err := doc.ExportIssues()
	return map[string]any{"revision": revision, "issues": issues}, err
}
func (s *Store) exportFiles(ctx context.Context, owner string, ids []string) (map[string]exchange.File, error) {
	result := map[string]exchange.File{}
	var total int64
	for _, id := range ids {
		file, row, err := s.Assets.Content(ctx, owner, id)
		if err != nil {
			return nil, err
		}
		total += row.ByteSize
		if row.ByteSize < 0 || total > exchange.MaxBytes {
			file.Close()
			return nil, fault.New(413, "export_too_large", "文稿素材总量不能超过 100 MiB")
		}
		content, err := io.ReadAll(io.LimitReader(file, row.ByteSize+1))
		file.Close()
		if err != nil {
			return nil, err
		}
		if int64(len(content)) != row.ByteSize {
			return nil, fault.New(422, "asset_integrity", "素材在导出前发生变化")
		}
		result[id] = exchange.File{Filename: row.OriginalFilename, MIME: row.MIMEType, Content: content}
	}
	return result, nil
}
func (s *Store) Export(ctx context.Context, owner, id string, revision int64, format string, codec *exchange.Codec) ([]byte, string, error) {
	project, doc, err := s.Snapshot(ctx, owner, id, revision)
	if err != nil {
		return nil, "", err
	}
	switch format {
	case "json":
		raw, err := jsonio.Bytes(map[string]any{"title": project.Title, "document": doc.Value})
		return raw, "application/json", err
	case "fplppt":
		ids, err := s.validateAssets(ctx, owner, doc)
		if err != nil {
			return nil, "", err
		}
		files, err := s.exportFiles(ctx, owner, ids)
		if err != nil {
			return nil, "", err
		}
		raw, err := exchange.Package(project.Title, doc, files)
		return raw, "application/zip", err
	case "pptx":
		expanded, issues, err := doc.Resolve()
		if err != nil {
			return nil, "", err
		}
		for _, issue := range issues {
			if issue.Code == "toc_overflow" {
				return nil, "", fault.New(422, "toc_overflow", "目录未完全展示，请先添加目录续页")
			}
		}
		if _, err := s.validateAssets(ctx, owner, doc); err != nil {
			return nil, "", err
		}
		files, err := s.exportFiles(ctx, owner, expanded.RenderedAssetIDs())
		if err != nil {
			return nil, "", err
		}
		raw, err := codec.Encode(ctx, expanded, files)
		return raw, "application/vnd.openxmlformats-officedocument.presentationml.presentation", err
	default:
		return nil, "", fault.New(422, "unsupported_format", "导出格式无效")
	}
}
