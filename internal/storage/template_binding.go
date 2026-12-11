package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

type TemplatePreview struct {
	DocumentRevision int64             `json:"document_revision"`
	TemplateRevision *int64            `json:"template_revision"`
	Token            string            `json:"preview_token"`
	Changes          []string          `json:"changes"`
	Affected         []string          `json:"affected_slides"`
	Issues           []document.Object `json:"issues"`
	Document         json.RawMessage   `json:"document"`
}

func previewStale() error {
	return fault.New(409, "template_preview_stale", "预览已失效，请重新预览模板变更")
}

func (s *Store) templatePreview(ctx context.Context, owner, id string, request document.Object, applying bool) (Project, TemplatePreview, document.Document, error) {
	current, doc, err := load(ctx, s.db, owner, id)
	var preview TemplatePreview
	if err != nil {
		return current, preview, doc, err
	}
	expected := int64(intValue(request["expected_revision"]))
	if current.Revision != expected {
		return current, preview, doc, fault.Revision(expected, current.Revision, current)
	}
	var target document.Object
	if request["action"] != "unbind" {
		templateID, _ := request["template_id"].(string)
		if templateID == "" || request["template_revision"] == nil {
			return current, preview, doc, fault.New(422, "validation_error", "请选择模板及对应版本")
		}
		row, err := s.LibraryGet(ctx, owner, "templates", templateID)
		if err != nil {
			var public *fault.Error
			if applying && errors.As(err, &public) && public.Status == 404 {
				err = previewStale()
			}
			return current, preview, doc, err
		}
		revision := int64(intValue(request["template_revision"]))
		if row.Revision != revision {
			return current, preview, doc, fault.Revision(revision, row.Revision, row)
		}
		raw, err := json.Marshal(row)
		if err != nil {
			return current, preview, doc, err
		}
		if err := json.Unmarshal(raw, &target); err != nil {
			return current, preview, doc, err
		}
		preview.TemplateRevision = &row.Revision
	}
	change, err := doc.ChangeTemplate(request, target)
	if err != nil {
		return current, preview, doc, err
	}
	preview.DocumentRevision = current.Revision
	preview.Document, err = change.Document.JSON()
	if err != nil {
		return current, preview, doc, err
	}
	preview.Changes, preview.Affected, preview.Issues = change.Changes, change.Affected, change.Issues
	normalizedRequest := document.Object{}
	for key, value := range request {
		if key != "preview_token" {
			normalizedRequest[key] = value
		}
	}
	canonical, err := jsonio.PythonJSON(map[string]any{"project": current, "target": target, "request": normalizedRequest, "result": change.Document.Value})
	if err != nil {
		return current, preview, doc, err
	}
	sum := sha256.Sum256(canonical)
	preview.Token = hex.EncodeToString(sum[:])
	return current, preview, change.Document, nil
}
func (s *Store) PreviewTemplate(ctx context.Context, owner, id string, request document.Object) (TemplatePreview, error) {
	_, preview, _, err := s.templatePreview(ctx, owner, id, request, false)
	return preview, err
}
func (s *Store) ApplyTemplate(ctx context.Context, owner, id, operation string, request document.Object) (Project, error) {
	hash, err := fingerprint(request)
	if err != nil {
		return Project{}, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-template-apply", Resource: id, Request: operation, Fingerprint: hash}
	if result, found, err := replay(ctx, s.db, scope); found || err != nil {
		return result, err
	}
	current, preview, candidate, err := s.templatePreview(ctx, owner, id, request, true)
	if err != nil {
		if saved, found, replayError := replay(ctx, s.db, scope); found || replayError != nil {
			return saved, replayError
		}
		return Project{}, err
	}
	if request["preview_token"] != preview.Token {
		return Project{}, previewStale()
	}
	pin := func(tx *sql.Tx) error {
		if request["action"] == "unbind" {
			return nil
		}
		changed, err := tx.ExecContext(ctx, "UPDATE presentation_templates SET revision=revision WHERE owner_user_id=? AND id=? AND revision=?", owner, request["template_id"], intValue(request["template_revision"]))
		if err != nil {
			return err
		}
		count, err := changed.RowsAffected()
		if err != nil {
			return err
		}
		if count != 1 {
			return previewStale()
		}
		return nil
	}
	return s.savePinned(ctx, scope, current.Title, current.Revision, candidate, pin)
}
