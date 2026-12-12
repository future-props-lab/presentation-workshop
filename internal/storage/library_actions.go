package storage

import (
	"context"
	"database/sql"
	"errors"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/google/uuid"
)

func (s *Store) LibraryDelete(ctx context.Context, owner, kind, id, request string, expected int64) (err error) {
	table, _, resourceKind, err := libraryTable(kind)
	if err != nil {
		return err
	}
	if s.References == nil {
		return fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	if expected < 0 {
		return fault.New(422, "validation_error", "需要有效的模板修订版本")
	}
	hash, err := fingerprint(map[string]any{"kind": kind, "id": id, "expected_revision": expected})
	if err != nil {
		return err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-" + resourceKind + "-delete", Resource: id, Request: request, Fingerprint: hash}
	committed := false
	read := func(q operations.Query) (bool, error) {
		_, found, err := operations.Lookup(ctx, q, scope)
		return found, err
	}
	defer func() {
		if err != nil && !committed {
			if found, replayError := read(s.db); found {
				err = replayError
			}
		}
	}()
	if found, err := read(s.db); err != nil || found {
		return err
	}
	current, err := s.LibraryGet(ctx, owner, kind, id)
	if err != nil {
		return err
	}
	if current.Revision != expected {
		return fault.Revision(expected, current.Revision, current)
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return err
	}
	refRequest := uuid.NewSHA1(uuid.NameSpaceURL, []byte(scope.Kind+"\x00"+owner+"\x00"+id+"\x00"+request)).String()
	p, err := s.References.Prepare(ctx, owner, assets.ReferenceChange{RequestID: refRequest, Kind: resourceKind, ResourceID: id, Expected: expected, Assets: []string{}})
	if err != nil {
		s.References.AbortOnError(err, p)
		return err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if found, err := read(tx); err != nil || found {
			return err
		}
		fresh, err := libraryLoad(ctx, tx, owner, kind, id)
		if err != nil {
			return err
		}
		if fresh.Revision != expected {
			return fault.Revision(expected, fresh.Revision, fresh)
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE owner_user_id=? AND id=? AND revision=?", owner, id, expected); err != nil {
			return err
		}
		if err := s.References.Record(ctx, tx, p, expected+1, true); err != nil {
			return err
		}
		return operations.Record(ctx, tx, scope, map[string]bool{"deleted": true})
	})
	if err != nil {
		s.References.AbortOnError(err, p)
		return err
	}
	committed = true
	return s.deliver(ctx, p)
}
func (s *Store) LibraryDocument(ctx context.Context, owner, kind, id, request, name string, expected int64, refresh func(context.Context) error) (Project, error) {
	if err := title(name); err != nil {
		return Project{}, err
	}
	// Bind the request to the user's input. Only a new request needs to load
	// the source. The copy stays independent when that source changes or goes away.
	hash, err := fingerprint(map[string]any{"kind": kind, "source": id, "revision": expected, "title": name})
	if err != nil {
		return Project{}, err
	}
	target := creationID(owner, request)
	scope := operations.Scope{Owner: owner, Kind: "presentation-create", Resource: target, Request: request, Fingerprint: hash}
	saved, err := writeProject(ctx, s, scope, refresh, replayProject, func() (projectChange[Project], error) {
		doc, err := s.deriveDocument(ctx, owner, kind, id, name, expected)
		if err != nil {
			return projectChange[Project]{}, err
		}
		pin := func(tx *sql.Tx) error {
			source, err := libraryLoad(ctx, tx, owner, kind, id)
			if err != nil {
				return err
			}
			if source.Revision != expected {
				return fault.Revision(expected, source.Revision, source)
			}
			return nil
		}
		return s.planCreation(ctx, owner, target, name, doc, pin)
	})
	var problem *fault.Error
	if !errors.As(err, &problem) || problem.Code != "idempotency_conflict" {
		return saved, err
	}
	// Older versions fingerprinted the rendered document. Verify the original
	// bytes under the old scheme only when the source revision still matches.
	doc, loadErr := s.deriveDocument(ctx, owner, kind, id, name, expected)
	if loadErr != nil {
		return Project{}, err
	}
	raw, loadErr := doc.JSON()
	if loadErr != nil {
		return Project{}, err
	}
	return s.Create(ctx, owner, request, name, raw, refresh)
}

func (s *Store) deriveDocument(ctx context.Context, owner, kind, id, name string, expected int64) (document.Document, error) {
	source, err := s.LibraryGet(ctx, owner, kind, id)
	if err != nil {
		return document.Document{}, err
	}
	if source.Revision != expected {
		return document.Document{}, fault.Revision(expected, source.Revision, source)
	}
	var doc document.Document
	if kind == "templates" {
		definition, err := document.NormalizeTemplate(source.Definition)
		if err != nil {
			return document.Document{}, err
		}
		doc, err = document.TemplateDocument(definition, source.Title)
		if err != nil {
			return document.Document{}, err
		}
		binding := doc.Value["template"].(map[string]any)
		binding["template_id"] = source.ID
		binding["template_revision"] = source.Revision
		slides := doc.Value["slides"].([]any)
		page := slides[0].(map[string]any)
		page["page_type"] = "cover"
		if intValue(definition["version"]) == 2 {
			page, err = document.DefaultPage(definition, "cover", "template-preview", &source.ID, source.Revision)
			if err != nil {
				return document.Document{}, err
			}
			slides[0] = page
		}
		page["title"] = name
	} else {
		doc, err = document.Normalize(source.Document)
		if err != nil {
			return document.Document{}, err
		}
	}
	raw, err := doc.JSON()
	if err != nil {
		return document.Document{}, err
	}
	return document.Normalize(raw)
}
