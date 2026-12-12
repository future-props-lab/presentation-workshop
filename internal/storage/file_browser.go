package storage

import (
	"context"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/protocol"
)

// FileProjects is the owner-scoped projection; Core never infers application tables.
func (s *Store) FileProjects(ctx context.Context, owner string) ([]protocol.FileProjectSummary, error) {
	return assets.ScanFileProjects(s.db.QueryContext(ctx, "SELECT id,title FROM presentation_projects WHERE owner_user_id=? ORDER BY updated_at DESC,id", owner))
}

// Use the provider's authoritative document policy, including pinned and effective templates.
func (s *Store) FileProjectReferences(ctx context.Context, owner, id string) ([]string, error) {
	_, doc, err := load(ctx, s.db, owner, id)
	if err != nil {
		return nil, err
	}
	return doc.AssetIDs()
}
