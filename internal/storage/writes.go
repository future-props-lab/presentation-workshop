package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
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
func replay(ctx context.Context, q operations.Query, scope operations.Scope) (Project, bool, error) {
	raw, found, err := operations.Lookup(ctx, q, scope)
	var result Project
	if err != nil || !found {
		return result, found, err
	}
	err = json.Unmarshal(raw, &result)
	if err == nil && result.ID == "" {
		err = errors.New("原演示操作回执无效")
	}
	return result, true, err
}
func (s *Store) rollback(p retention.Prepared, err error) {
	var uncertain *sqlite.CommitError
	if errors.As(err, &uncertain) {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if s.References.AbortAfterRollback(ctx, p) == nil {
		_ = s.References.Deliver(ctx, p.Owner, p.RequestID)
	}
}
func (s *Store) deliver(ctx context.Context, p retention.Prepared) error {
	if err := s.References.Deliver(ctx, p.Owner, p.RequestID); err != nil {
		return fault.New(503, "retention_unconfirmed", "文稿已保存，素材引用回执仍待核对；请读取原操作")
	}
	return nil
}
func (s *Store) Create(ctx context.Context, owner, request, name string, raw json.RawMessage) (Project, error) {
	var result Project
	if s.References == nil {
		return result, fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	if err := title(name); err != nil {
		return result, err
	}
	doc, err := document.Normalize(raw)
	if err != nil {
		return result, err
	}
	if err := s.templateSources(ctx, owner, doc); err != nil {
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
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-create\x00"+owner+"\x00"+request)).String()
	scope := operations.Scope{Owner: owner, Kind: "presentation-create", Resource: id, Request: request, Fingerprint: hash}
	if result, found, err := replay(ctx, s.db, scope); err != nil || found {
		return result, err
	}
	ids, err := s.validateAssets(ctx, owner, doc)
	if err != nil {
		return result, err
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return result, err
	}
	p, err := s.References.Prepare(ctx, owner, assets.ReferenceChange{RequestID: id, Kind: "project", ResourceID: id, Expected: -1, Assets: ids})
	if err != nil {
		if result, found, replayError := replay(ctx, s.db, scope); found || replayError != nil {
			return result, replayError
		}
		s.rollback(p, err)
		return result, err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if saved, found, err := replay(ctx, tx, scope); err != nil || found {
			result = saved
			return err
		}
		stamp := now()
		_, err := tx.ExecContext(ctx, "INSERT INTO presentation_projects(id,owner_user_id,title,document,revision,created_at,updated_at) VALUES(?,?,?,?,0,?,?)", id, owner, name, string(raw), stamp, stamp)
		if err != nil {
			return err
		}
		if err := s.References.Record(ctx, tx, p, 0, false); err != nil {
			return err
		}
		result = Project{ID: id, Title: name, Document: raw, CreatedAt: timestamp(stamp), UpdatedAt: timestamp(stamp)}
		return operations.Record(ctx, tx, scope, result)
	})
	if err != nil {
		s.rollback(p, err)
		return result, err
	}
	return result, s.deliver(ctx, p)
}
func (s *Store) Put(ctx context.Context, owner, id, request, name string, expected int64, raw json.RawMessage) (Project, error) {
	candidate, err := document.Normalize(raw)
	if err != nil {
		return Project{}, err
	}
	hash, err := fingerprint(map[string]any{"title": name, "document": json.RawMessage(raw), "expected_revision": expected})
	if err != nil {
		return Project{}, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-save", Resource: id, Request: request, Fingerprint: hash}
	return s.save(ctx, scope, name, expected, candidate)
}
func (s *Store) Edit(ctx context.Context, owner, id string, batch document.Batch) (Project, error) {
	hash, err := batch.Fingerprint()
	if err != nil {
		return Project{}, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation", Resource: id, Request: batch.RequestID, Fingerprint: hash}
	if result, found, err := replay(ctx, s.db, scope); err != nil || found {
		return result, err
	}
	current, doc, err := load(ctx, s.db, owner, id)
	if err != nil {
		return current, err
	}
	if current.Revision != batch.Expected {
		if saved, found, replayError := replay(ctx, s.db, scope); found || replayError != nil {
			return saved, replayError
		}
		return current, fault.Revision(batch.Expected, current.Revision, current)
	}
	candidate, err := doc.Apply(batch)
	if err != nil {
		return Project{}, err
	}
	return s.save(ctx, scope, current.Title, batch.Expected, candidate)
}
func (s *Store) save(ctx context.Context, scope operations.Scope, name string, expected int64, candidate document.Document) (result Project, err error) {
	return s.savePinned(ctx, scope, name, expected, candidate, nil)
}
func (s *Store) savePinned(ctx context.Context, scope operations.Scope, name string, expected int64, candidate document.Document, pin func(*sql.Tx) error) (result Project, err error) {
	committed := false
	defer func() {
		if err != nil && !committed {
			if saved, found, replayError := replay(ctx, s.db, scope); found {
				result, err = saved, replayError
			}
		}
	}()
	if s.References == nil {
		return result, fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	if err := title(name); err != nil {
		return result, err
	}
	if expected < 0 {
		return result, fault.New(422, "validation_error", "需要有效的文稿修订版本")
	}
	if result, found, err := replay(ctx, s.db, scope); err != nil || found {
		return result, err
	}
	current, doc, err := load(ctx, s.db, scope.Owner, scope.Resource)
	if err != nil {
		return result, err
	}
	if err := doc.CheckReplacement(candidate); err != nil {
		return result, err
	}
	if current.Revision != expected {
		return result, fault.Revision(expected, current.Revision, current)
	}
	if err := s.templateSources(ctx, scope.Owner, candidate); err != nil {
		return result, err
	}
	ids, err := s.validateAssets(ctx, scope.Owner, candidate)
	if err != nil {
		return result, err
	}
	raw, err := candidate.JSON()
	if err != nil {
		return result, err
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return result, err
	}
	request := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-write\x00"+scope.Owner+"\x00"+scope.Resource+"\x00"+scope.Kind+"\x00"+scope.Request)).String()
	p, err := s.References.Prepare(ctx, scope.Owner, assets.ReferenceChange{RequestID: request, Kind: "project", ResourceID: scope.Resource, Expected: expected, Assets: ids})
	if err != nil {
		if result, found, replayError := replay(ctx, s.db, scope); found || replayError != nil {
			return result, replayError
		}
		s.rollback(p, err)
		return result, err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if saved, found, err := replay(ctx, tx, scope); err != nil || found {
			result = saved
			return err
		}
		fresh, _, err := load(ctx, tx, scope.Owner, scope.Resource)
		if err != nil {
			return err
		}
		if fresh.Revision != expected {
			return fault.Revision(expected, fresh.Revision, fresh)
		}
		if pin != nil {
			if err := pin(tx); err != nil {
				return err
			}
		}
		stamp := now()
		update, err := tx.ExecContext(ctx, "UPDATE presentation_projects SET title=?,document=?,revision=revision+1,updated_at=? WHERE owner_user_id=? AND id=? AND revision=?", name, string(raw), stamp, scope.Owner, scope.Resource, expected)
		if err != nil {
			return err
		}
		count, err := update.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return fault.New(409, "revision_conflict", "文稿已被其他操作更新")
		}
		if err := s.References.Record(ctx, tx, p, expected+1, false); err != nil {
			return err
		}
		result = Project{ID: scope.Resource, Title: name, Document: raw, Revision: expected + 1, CreatedAt: fresh.CreatedAt, UpdatedAt: timestamp(stamp)}
		return operations.Record(ctx, tx, scope, result)
	})
	if err != nil {
		s.rollback(p, err)
		return result, err
	}
	committed = true
	return result, s.deliver(ctx, p)
}
func (s *Store) Delete(ctx context.Context, owner, id, request string, expected int64) (err error) {
	if s.References == nil {
		return fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	if expected < 0 {
		return fault.New(422, "validation_error", "需要有效的文稿修订版本")
	}
	hash, err := fingerprint(map[string]any{"project_id": id, "expected_revision": expected})
	if err != nil {
		return err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-delete", Resource: id, Request: request, Fingerprint: hash}
	committed := false
	defer func() {
		if err != nil && !committed {
			if _, found, replayError := operations.Lookup(ctx, s.db, scope); found {
				err = replayError
			}
		}
	}()
	read := func(q operations.Query) (bool, error) {
		_, found, err := operations.Lookup(ctx, q, scope)
		return found, err
	}
	if found, err := read(s.db); err != nil || found {
		return err
	}
	current, _, err := load(ctx, s.db, owner, id)
	if err != nil {
		return err
	}
	if current.Revision != expected {
		return fault.Revision(expected, current.Revision, current)
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return err
	}
	refRequest := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-delete\x00"+owner+"\x00"+id+"\x00"+request)).String()
	p, err := s.References.Prepare(ctx, owner, assets.ReferenceChange{RequestID: refRequest, Kind: "project", ResourceID: id, Expected: expected, Assets: []string{}})
	if err != nil {
		if found, replayError := read(s.db); found || replayError != nil {
			return replayError
		}
		s.rollback(p, err)
		return err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if found, err := read(tx); err != nil || found {
			return err
		}
		fresh, _, err := load(ctx, tx, owner, id)
		if err != nil {
			return err
		}
		if fresh.Revision != expected {
			return fault.Revision(expected, fresh.Revision, fresh)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM presentation_projects WHERE owner_user_id=? AND id=? AND revision=?", owner, id, expected); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM project_operation_receipts WHERE owner_user_id=? AND resource_kind='presentation' AND resource_id=?", owner, id); err != nil {
			return err
		}
		if err := s.References.Record(ctx, tx, p, expected+1, true); err != nil {
			return err
		}
		return operations.Record(ctx, tx, scope, map[string]bool{"deleted": true})
	})
	if err != nil {
		s.rollback(p, err)
		return err
	}
	committed = true
	return s.deliver(ctx, p)
}
