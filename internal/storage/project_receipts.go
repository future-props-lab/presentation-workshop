package storage

import (
	"context"
	"database/sql"
	"encoding/json"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
)

// Earlier versions retained full results after permanent deletion. A replay
// returns the original revision only while its own project still exists.
func replayProject(ctx context.Context, q operations.Query, scope operations.Scope) (Project, bool, error) {
	raw, found, err := operations.Lookup(ctx, q, scope)
	if err != nil || !found {
		return Project{}, found, err
	}
	var saved Project
	if json.Unmarshal(raw, &saved) != nil || saved.ID == "" || !matchesProject(scope, saved.ID) {
		return Project{}, false, fault.New(503, "invalid_creation_receipt", "文稿操作回执不匹配")
	}
	if err := requireProject(ctx, q, scope.Owner, saved.ID); err != nil {
		return Project{}, false, err
	}
	return saved, true, nil
}

func matchesProject(scope operations.Scope, id string) bool {
	// File-backed imports use the archive ID. A file-free import also has
	// an inner creation receipt for its independently derived project ID.
	return id == scope.Resource || (scope.Kind == "presentation-import" && id == creationID(scope.Owner, "import-"+scope.Resource))
}

func requireProject(ctx context.Context, q operations.Query, owner, id string) error {
	var exists bool
	if err := q.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM presentation_projects WHERE owner_user_id=? AND id=?)", owner, id).Scan(&exists); err != nil {
		return err
	}
	if !exists {
		return fault.New(410, "operation_result_erased", "此操作所属的文稿已删除")
	}
	return nil
}

func eraseProjectResults(ctx context.Context, tx *sql.Tx, owner, id string) error {
	if err := eraseDocumentImport(ctx, tx, owner, id); err != nil {
		return err
	}
	for _, kind := range []string{"presentation-create", "presentation-save", "presentation", "presentation-template-apply", "presentation-import"} {
		if err := operations.EraseResource(ctx, tx, owner, kind, id, ""); err != nil {
			return err
		}
	}
	return nil
}

// Link an outer import to a file-free inner creation by both deterministic
// identities. An ordinary creation can carry an "import-" request ID too.
// Never erase a separate file-backed archive on that basis.
func eraseDocumentImport(ctx context.Context, tx *sql.Tx, owner, id string) error {
	var request, resource string
	err := tx.QueryRowContext(ctx, `SELECT i.request_id, i.resource_id FROM project_operation_receipts c
 JOIN project_operation_receipts i ON i.owner_user_id=c.owner_user_id
  AND i.resource_kind='presentation-import' AND c.request_id='import-'||i.resource_id
 WHERE c.owner_user_id=? AND c.resource_kind='presentation-create' AND c.resource_id=?`, owner, id).Scan(&request, &resource)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	key, archiveID := importIDs(owner, request)
	if archiveID != resource || creationID(owner, "import-"+archiveID) != id {
		return nil
	}
	var archive bool
	if err := tx.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=?)", owner, key.BatchID).Scan(&archive); err != nil {
		return err
	}
	if archive {
		return nil
	}
	return operations.EraseResource(ctx, tx, owner, "presentation-import", archiveID, "")
}
