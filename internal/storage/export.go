package storage

import (
	"context"
	"io"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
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

// CollectExportAssets is the storage adapter for an already captured document.
// The use case chooses the format and selected rendered files; this adapter
// retains original authorization, bounded reads and file integrity checks.
func (s *Store) CollectExportAssets(ctx context.Context, owner string, doc document.Document, selected []string) (map[string]exchange.File, error) {
	ids, err := s.validateAssets(ctx, owner, doc)
	if err != nil {
		return nil, err
	}
	if selected != nil {
		ids = selected
	}
	return s.exportFiles(ctx, owner, ids)
}
