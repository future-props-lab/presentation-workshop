package storage

import (
	"context"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"time"
)

// ResumeImportOutcomes delivers known source decisions only. It never parses
// an upload, stages a file, invents a decision, or starts a business request.
func (s *Store) ResumeImportOutcomes(ctx context.Context) error {
	select {
	case s.importGate <- struct{}{}:
		defer func() { <-s.importGate }()
	default:
		return nil
	}
	rows, err := s.db.QueryContext(ctx, "SELECT owner_user_id,batch_id,source_sha256 FROM presentation_import_batches WHERE state IN ('commit','abort') ORDER BY updated_at LIMIT 50")
	if err != nil {
		return err
	}
	type pending struct {
		owner string
		key   assets.ArchiveKey
	}
	items := []pending{}
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.owner, &item.key.BatchID, &item.key.SourceSHA); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	var first error
	for _, item := range items {
		if _, err := s.deliverImport(ctx, item.owner, item.key); err != nil && first == nil {
			first = err
		}
	}
	return first
}
func (s *Store) RunImportOutcomes(ctx context.Context) {
	ticker := time.NewTicker(time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			_ = s.ResumeImportOutcomes(ctx)
		}
	}
}
