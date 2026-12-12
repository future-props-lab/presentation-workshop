package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/google/uuid"
)

func fingerprint(value any) (string, error) {
	raw, err := jsonio.PythonJSONCompact(value)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
func (s *Store) deliver(ctx context.Context, p retention.Prepared) error {
	if err := s.References.Deliver(ctx, p.Owner, p.RequestID); err != nil {
		return fault.New(503, "retention_unconfirmed", "文稿已保存，素材引用回执仍待核对；请读取原操作")
	}
	return nil
}
func creationID(owner, request string) string {
	return uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-create\x00"+owner+"\x00"+request)).String()
}

func (s *Store) Create(ctx context.Context, owner, request, name string, raw json.RawMessage, refresh func(context.Context) error) (Project, error) {
	var result Project
	if err := title(name); err != nil {
		return result, err
	}
	doc, err := document.Normalize(raw)
	if err != nil {
		return result, err
	}
	raw, err = doc.JSON()
	if err != nil {
		return result, err
	}
	hash, err := fingerprint(map[string]any{"title": name, "document": raw})
	if err != nil {
		return result, err
	}
	id := creationID(owner, request)
	scope := operations.Scope{Owner: owner, Kind: "presentation-create", Resource: id, Request: request, Fingerprint: hash}

	return writeProject(ctx, s, scope, refresh, replayProject, func() (projectChange[Project], error) {
		return s.planCreation(ctx, owner, id, name, doc, nil)
	})
}

func (s *Store) planCreation(ctx context.Context, owner, id, name string, doc document.Document, pin func(*sql.Tx) error) (projectChange[Project], error) {
	var empty projectChange[Project]
	if err := s.templateSources(ctx, owner, doc); err != nil {
		return empty, err
	}
	ids, err := s.validateAssets(ctx, owner, doc)
	if err != nil {
		return empty, err
	}
	raw, err := doc.JSON()
	if err != nil {
		return empty, err
	}
	return projectChange[Project]{request: id, expected: -1, assets: ids, apply: func(tx *sql.Tx) (Project, error) {
		if pin != nil {
			if err := pin(tx); err != nil {
				return Project{}, err
			}
		}
		stamp := now()
		if err := operations.RequireProjectInsert(tx.ExecContext(ctx, "INSERT INTO presentation_projects(id,owner_user_id,title,document,revision,created_at,updated_at) VALUES(?,?,?,?,0,?,?)", id, owner, name, string(raw), stamp, stamp)); err != nil {
			return Project{}, err
		}
		return Project{ID: id, Title: name, Document: raw, CreatedAt: timestamp(stamp), UpdatedAt: timestamp(stamp)}, nil
	}}, nil
}

func (s *Store) Put(ctx context.Context, owner, id, request, name string, expected int64, raw json.RawMessage, refresh func(context.Context) error) (Project, error) {
	candidate, err := document.Normalize(raw)
	if err != nil {
		return Project{}, err
	}
	hash, err := fingerprint(map[string]any{"title": name, "document": json.RawMessage(raw), "expected_revision": expected})
	if err != nil {
		return Project{}, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-save", Resource: id, Request: request, Fingerprint: hash}

	return s.save(ctx, scope, expected, refresh, func(Project, document.Document) (projectDraft, error) {
		return projectDraft{name: name, doc: candidate}, nil
	})
}

func (s *Store) Edit(ctx context.Context, owner, id string, batch document.Batch, refresh func(context.Context) error) (Project, error) {
	hash, err := batch.Fingerprint()
	if err != nil {
		return Project{}, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation", Resource: id, Request: batch.RequestID, Fingerprint: hash}

	return s.save(ctx, scope, batch.Expected, refresh, func(current Project, doc document.Document) (projectDraft, error) {
		candidate, err := doc.Apply(batch)
		return projectDraft{name: current.Title, doc: candidate}, err
	})
}

type projectDraft struct {
	name string
	doc  document.Document
	pin  func(*sql.Tx) error
}

func (s *Store) save(ctx context.Context, scope operations.Scope, expected int64, refresh func(context.Context) error,
	edit func(Project, document.Document) (projectDraft, error)) (Project, error) {
	if expected < 0 {
		return Project{}, fault.New(422, "validation_error", "需要有效的文稿修订版本")
	}
	return writeProject(ctx, s, scope, refresh, replayProject, func() (projectChange[Project], error) {
		var empty projectChange[Project]
		current, doc, err := load(ctx, s.db, scope.Owner, scope.Resource)
		if err != nil {
			return empty, err
		}
		if current.Revision != expected {
			return empty, fault.Revision(expected, current.Revision, current)
		}
		draft, err := edit(current, doc)
		if err != nil {
			return empty, err
		}
		if err := title(draft.name); err != nil {
			return empty, err
		}
		if err := doc.CheckReplacement(draft.doc); err != nil {
			return empty, err
		}
		if err := s.templateSources(ctx, scope.Owner, draft.doc); err != nil {
			return empty, err
		}
		ids, err := s.validateAssets(ctx, scope.Owner, draft.doc)
		if err != nil {
			return empty, err
		}
		raw, err := draft.doc.JSON()
		if err != nil {
			return empty, err
		}
		request := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-write\x00"+scope.Owner+"\x00"+scope.Resource+"\x00"+scope.Kind+"\x00"+scope.Request)).String()

		return projectChange[Project]{request: request, expected: expected, assets: ids, apply: func(tx *sql.Tx) (Project, error) {
			fresh, _, err := load(ctx, tx, scope.Owner, scope.Resource)
			if err != nil {
				return Project{}, err
			}
			if fresh.Revision != expected {
				return Project{}, fault.Revision(expected, fresh.Revision, fresh)
			}
			if draft.pin != nil {
				if err := draft.pin(tx); err != nil {
					return Project{}, err
				}
			}
			stamp := now()
			if err := operations.RequireProjectUpdate(tx.ExecContext(ctx, "UPDATE presentation_projects SET title=?,document=?,revision=revision+1,updated_at=? WHERE owner_user_id=? AND id=? AND revision=?", draft.name, string(raw), stamp, scope.Owner, scope.Resource, expected)); err != nil {
				return Project{}, err
			}
			return Project{ID: scope.Resource, Title: draft.name, Document: raw, Revision: expected + 1, CreatedAt: fresh.CreatedAt, UpdatedAt: timestamp(stamp)}, nil
		}}, nil
	})
}

func (s *Store) Delete(ctx context.Context, owner, id, request string, expected int64, refresh func(context.Context) error) error {
	if expected < 0 {
		return fault.New(422, "validation_error", "需要有效的文稿修订版本")
	}
	hash, err := fingerprint(map[string]any{"project_id": id, "expected_revision": expected})
	if err != nil {
		return err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-delete", Resource: id, Request: request, Fingerprint: hash}

	_, err = writeProject(ctx, s, scope, refresh, operations.Lookup, func() (projectChange[json.RawMessage], error) {
		current, _, err := load(ctx, s.db, owner, id)
		if err != nil {
			return projectChange[json.RawMessage]{}, err
		}
		if current.Revision != expected {
			return projectChange[json.RawMessage]{}, fault.Revision(expected, current.Revision, current)
		}
		refRequest := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-delete\x00"+owner+"\x00"+id+"\x00"+request)).String()

		return projectChange[json.RawMessage]{request: refRequest, expected: expected, deleted: true, assets: []string{}, apply: func(tx *sql.Tx) (json.RawMessage, error) {
			if err := operations.RequireProjectUpdate(tx.ExecContext(ctx, "DELETE FROM presentation_projects WHERE owner_user_id=? AND id=? AND revision=?", owner, id, expected)); err != nil {
				return nil, err
			}
			if err := eraseProjectResults(ctx, tx, owner, id); err != nil {
				return nil, err
			}
			return json.RawMessage(`{"deleted":true}`), nil
		}}, nil
	})
	return err
}
