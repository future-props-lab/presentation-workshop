package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/google/uuid"
)

type LibraryBundle struct {
	Template LibraryRecord `json:"template"`
	Example  LibraryRecord `json:"example"`
}

// ImportLibraryBundle publishes the template and the bound example in one
// business transaction. Prepared references are durable across interruption.
func (s *Store) ImportLibraryBundle(ctx context.Context, owner, request string, template, example LibraryBody) (result LibraryBundle, err error) {
	if s.References == nil {
		return result, fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	if err := title(template.Title); err != nil {
		return result, err
	}
	if err := title(example.Title); err != nil {
		return result, err
	}
	definition, err := document.NormalizeTemplate(template.Definition)
	if err != nil {
		return result, err
	}
	templateDoc, err := document.TemplateDocument(definition, template.Title)
	if err != nil {
		return result, err
	}
	doc, err := document.Normalize(example.Document)
	if err != nil {
		return result, err
	}
	hash, err := fingerprint(map[string]any{"template": template, "example": example})
	if err != nil {
		return result, err
	}
	templateID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-bundle-template\x00"+owner+"\x00"+request)).String()
	exampleID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-bundle-example\x00"+owner+"\x00"+request)).String()
	scope := operations.Scope{Owner: owner, Kind: "presentation-library-import", Resource: templateID, Request: request, Fingerprint: hash}
	lookup := func(q operations.Query) (LibraryBundle, bool, error) {
		var saved LibraryBundle
		raw, found, err := operations.Lookup(ctx, q, scope)
		if err != nil || !found {
			return saved, found, err
		}
		err = json.Unmarshal(raw, &saved)
		if err == nil && (saved.Template.ID == "" || saved.Example.ID == "") {
			err = errors.New("模板组合导入回执无效")
		}
		return saved, true, err
	}
	if saved, found, err := lookup(s.db); err != nil || found {
		return saved, err
	}
	committed := false
	defer func() {
		if err != nil && !committed {
			if saved, found, replayError := lookup(s.db); found {
				result, err = saved, replayError
			}
		}
	}()
	version := max(4, intValue(doc.Value["version"]))
	if intValue(definition["version"]) == 2 {
		version = 5
	}
	doc.Value["version"] = version
	doc.Value["template"] = document.Object{"template_id": templateID, "template_revision": 0, "name": template.Title, "snapshot": definition}
	raw, err := doc.JSON()
	if err != nil {
		return result, err
	}
	doc, err = document.Normalize(raw)
	if err != nil {
		return result, err
	}
	// Normalize external layout-source pointers before inserting the new local
	// template; the explicit binding above remains pinned to this bundle.
	binding := doc.Value["template"]
	if err := s.templateSources(ctx, owner, doc); err != nil {
		return result, err
	}
	doc.Value["template"] = binding
	doc.Value["template"].(map[string]any)["template_id"] = templateID
	templateIDs, err := s.validateAssets(ctx, owner, templateDoc)
	if err != nil {
		return result, err
	}
	exampleIDs, err := s.validateAssets(ctx, owner, doc)
	if err != nil {
		return result, err
	}
	template.Definition, err = json.Marshal(definition)
	if err != nil {
		return result, err
	}
	example.Document, err = doc.JSON()
	if err != nil {
		return result, err
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return result, err
	}
	records := []struct {
		kind, id, column, name, description string
		content                             json.RawMessage
		ids                                 []string
	}{
		{"template", templateID, "definition", template.Title, template.Description, template.Definition, templateIDs},
		{"example", exampleID, "document", example.Title, example.Description, example.Document, exampleIDs},
	}
	prepared := []retention.Prepared{}
	abort := func(cause error) {
		for _, p := range prepared {
			s.rollback(p, cause)
		}
	}
	for _, record := range records {
		refID := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-bundle-reference\x00"+owner+"\x00"+record.id+"\x00"+request)).String()
		p, err := s.References.Prepare(ctx, owner, assets.ReferenceChange{RequestID: refID, Kind: record.kind, ResourceID: record.id, Expected: -1, Assets: record.ids})
		if err != nil {
			if saved, found, replayError := lookup(s.db); found || replayError != nil {
				return saved, replayError
			}
			prepared = append(prepared, p)
			abort(err)
			return result, err
		}
		prepared = append(prepared, p)
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if saved, found, err := lookup(tx); err != nil || found {
			result = saved
			return err
		}
		stamp := now()
		for i, record := range records {
			table := "presentation_templates"
			if record.kind == "example" {
				table = "presentation_examples"
			}
			_, err := tx.ExecContext(ctx, "INSERT INTO "+table+"(id,owner_user_id,title,description,"+record.column+",revision,created_at,updated_at) VALUES(?,?,?,?,?,0,?,?)", record.id, owner, record.name, record.description, string(record.content), stamp, stamp)
			if err != nil {
				return err
			}
			if err := s.References.Record(ctx, tx, prepared[i], 0, false); err != nil {
				return err
			}
			row := LibraryRecord{ID: record.id, Title: record.name, Description: record.description, Revision: 0, CreatedAt: timestamp(stamp), UpdatedAt: timestamp(stamp)}
			if record.kind == "template" {
				row.Definition = record.content
				result.Template = row
			} else {
				row.Document = record.content
				result.Example = row
			}
		}
		return operations.Record(ctx, tx, scope, result)
	})
	if err != nil {
		abort(err)
		return result, err
	}
	committed = true
	for _, p := range prepared {
		if err := s.deliver(ctx, p); err != nil {
			return result, err
		}
	}
	return result, nil
}
