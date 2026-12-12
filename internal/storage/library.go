package storage

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/google/uuid"
)

type LibraryRecord struct {
	ID          string          `json:"id"`
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Definition  json.RawMessage `json:"definition,omitempty"`
	Document    json.RawMessage `json:"document,omitempty"`
	Revision    int64           `json:"revision"`
	CreatedAt   string          `json:"created_at"`
	UpdatedAt   string          `json:"updated_at"`
}
type LibraryBody struct {
	Title       string          `json:"title"`
	Description string          `json:"description"`
	Definition  json.RawMessage `json:"definition"`
	Document    json.RawMessage `json:"document"`
	Expected    *int64          `json:"expected_revision"`
}
type LibraryList struct {
	Items []LibraryRecord `json:"items"`
	Total int64           `json:"total"`
}

func libraryTable(kind string) (string, string, string, error) {
	switch kind {
	case "templates":
		return "presentation_templates", "definition", "template", nil
	case "examples":
		return "presentation_examples", "document", "example", nil
	}
	return "", "", "", fault.New(422, "validation_error", "模板库类型无效")
}
func libraryLoad(ctx context.Context, q query, owner, kind, id string) (LibraryRecord, error) {
	var result LibraryRecord
	table, column, _, err := libraryTable(kind)
	if err != nil {
		return result, err
	}
	var raw string
	err = q.QueryRowContext(ctx, "SELECT id,title,description,"+column+",revision,CAST(created_at AS TEXT),CAST(updated_at AS TEXT) FROM "+table+" WHERE owner_user_id=? AND id=?", owner, id).Scan(&result.ID, &result.Title, &result.Description, &raw, &result.Revision, &result.CreatedAt, &result.UpdatedAt)
	if err == sql.ErrNoRows {
		return result, fault.New(404, "not_found", "模板或示例不存在")
	}
	if err != nil {
		return result, err
	}
	if kind == "templates" {
		definition, err := document.NormalizeTemplate([]byte(raw))
		if err != nil {
			return result, err
		}
		result.Definition, err = json.Marshal(definition)
		if err != nil {
			return result, err
		}
	} else {
		doc, err := document.Normalize([]byte(raw))
		if err != nil {
			return result, err
		}
		result.Document, err = doc.JSON()
		if err != nil {
			return result, err
		}
	}
	result.CreatedAt = timestamp(result.CreatedAt)
	result.UpdatedAt = timestamp(result.UpdatedAt)
	return result, nil
}
func (s *Store) LibraryGet(ctx context.Context, owner, kind, id string) (LibraryRecord, error) {
	return libraryLoad(ctx, s.db, owner, kind, id)
}
func (s *Store) LibraryList(ctx context.Context, owner, kind, term string, offset, limit int) (LibraryList, error) {
	result := LibraryList{Items: []LibraryRecord{}}
	table, column, _, err := libraryTable(kind)
	if err != nil {
		return result, err
	}
	if offset < 0 || limit < 1 || limit > 100 || utf8.RuneCountInString(term) > 120 {
		return result, fault.New(422, "validation_error", "模板分页参数无效")
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM `+table+` WHERE owner_user_id=? AND title LIKE ? ESCAPE '\'`, owner, search(term)).Scan(&result.Total); err != nil {
		return result, err
	}
	rows, err := s.db.QueryContext(ctx, `SELECT id,title,description,`+column+`,revision,CAST(created_at AS TEXT),CAST(updated_at AS TEXT) FROM `+table+` WHERE owner_user_id=? AND title LIKE ? ESCAPE '\' ORDER BY updated_at DESC,id LIMIT ? OFFSET ?`, owner, search(term), limit, offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item LibraryRecord
		var raw string
		if err := rows.Scan(&item.ID, &item.Title, &item.Description, &raw, &item.Revision, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return result, err
		}
		if kind == "templates" {
			definition, err := document.NormalizeTemplate([]byte(raw))
			if err != nil {
				return result, err
			}
			item.Definition, err = json.Marshal(definition)
			if err != nil {
				return result, err
			}
		} else {
			doc, err := document.Normalize([]byte(raw))
			if err != nil {
				return result, err
			}
			item.Document, err = doc.JSON()
			if err != nil {
				return result, err
			}
		}
		item.CreatedAt = timestamp(item.CreatedAt)
		item.UpdatedAt = timestamp(item.UpdatedAt)
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
func libraryReplay(ctx context.Context, q operations.Query, scope operations.Scope) (LibraryRecord, bool, error) {
	var result LibraryRecord
	raw, found, err := operations.Lookup(ctx, q, scope)
	if err != nil || !found {
		return result, found, err
	}
	err = json.Unmarshal(raw, &result)
	if err == nil && result.ID == "" {
		err = errors.New("模板库操作回执无效")
	}
	return result, true, err
}
func (s *Store) LibraryWrite(ctx context.Context, owner, kind, id, request string, input LibraryBody) (result LibraryRecord, err error) {
	if s.References == nil {
		return result, fault.New(503, "retention_unavailable", "素材引用协调器尚未连接")
	}
	table, column, resourceKind, err := libraryTable(kind)
	if err != nil {
		return result, err
	}
	if err := title(input.Title); err != nil {
		return result, err
	}
	if utf8.RuneCountInString(input.Description) > 1000 {
		return result, fault.New(422, "validation_error", "说明不能超过 1000 个字符")
	}
	var candidate document.Document
	var content json.RawMessage
	if kind == "templates" {
		definition, err := document.NormalizeTemplate(input.Definition)
		if err != nil {
			return result, err
		}
		candidate, err = document.TemplateDocument(definition, input.Title)
		if err != nil {
			return result, err
		}
		content, err = json.Marshal(definition)
		if err != nil {
			return result, err
		}
	} else {
		candidate, err = document.Normalize(input.Document)
		if err != nil {
			return result, err
		}
		if err := s.templateSources(ctx, owner, candidate); err != nil {
			return result, err
		}
		content, err = candidate.JSON()
		if err != nil {
			return result, err
		}
	}
	creating := id == ""
	expected := int64(-1)
	scopeKind := "presentation-" + resourceKind + "-create"
	if creating {
		id = uuid.NewSHA1(uuid.NameSpaceURL, []byte(scopeKind+"\x00"+owner+"\x00"+request)).String()
	} else {
		scopeKind = "presentation-" + resourceKind + "-save"
		if input.Expected == nil || *input.Expected < 0 {
			return result, fault.New(422, "validation_error", "需要模板或示例修订版本")
		}
		expected = *input.Expected
	}
	hash, err := fingerprint(map[string]any{"title": input.Title, "description": input.Description, "content": content, "expected_revision": expected})
	if err != nil {
		return result, err
	}
	scope := operations.Scope{Owner: owner, Kind: scopeKind, Resource: id, Request: request, Fingerprint: hash}
	committed := false
	defer func() {
		if err != nil && !committed {
			if saved, found, replayError := libraryReplay(ctx, s.db, scope); found {
				result, err = saved, replayError
			}
		}
	}()
	if result, found, err := libraryReplay(ctx, s.db, scope); err != nil || found {
		return result, err
	}
	var previous LibraryRecord
	if !creating {
		previous, err = libraryLoad(ctx, s.db, owner, kind, id)
		if err != nil {
			return result, err
		}
		if previous.Revision != expected {
			return result, fault.Revision(expected, previous.Revision, previous)
		}
		if kind == "templates" {
			var old, new map[string]any
			json.Unmarshal(previous.Definition, &old)
			json.Unmarshal(content, &new)
			if old["version"] == float64(2) && new["version"] != float64(2) {
				return result, fault.New(422, "template_downgrade", "当前模板包含原生场景，请更新客户端后保存")
			}
		} else {
			old, err := document.Normalize(previous.Document)
			if err != nil {
				return result, err
			}
			if candidate.SourceVersion < 5 && intValue(old.Value["version"]) >= 5 {
				return result, fault.New(422, "document_downgrade", "当前示例包含原生模板布局，请更新客户端后保存")
			}
			if candidate.SourceVersion < 4 && old.NeedsV4() {
				return result, fault.New(422, "document_downgrade", "当前示例包含模板数据，请更新客户端后保存")
			}
		}
	}
	ids, err := s.validateAssets(ctx, owner, candidate)
	if err != nil {
		return result, err
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return result, err
	}
	refRequest := uuid.NewSHA1(uuid.NameSpaceURL, []byte(scopeKind+"\x00"+owner+"\x00"+id+"\x00"+request)).String()
	p, err := s.References.Prepare(ctx, owner, assets.ReferenceChange{RequestID: refRequest, Kind: resourceKind, ResourceID: id, Expected: expected, Assets: ids})
	if err != nil {
		if saved, found, replayError := libraryReplay(ctx, s.db, scope); found || replayError != nil {
			return saved, replayError
		}
		s.References.AbortOnError(err, p)
		return result, err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		if saved, found, err := libraryReplay(ctx, tx, scope); err != nil || found {
			result = saved
			return err
		}
		stamp := now()
		revision := expected + 1
		created := timestamp(stamp)
		if creating {
			_, err := tx.ExecContext(ctx, "INSERT INTO "+table+"(id,owner_user_id,title,description,"+column+",revision,created_at,updated_at) VALUES(?,?,?,?,?,0,?,?)", id, owner, input.Title, input.Description, string(content), stamp, stamp)
			if err != nil {
				return err
			}
		} else {
			fresh, err := libraryLoad(ctx, tx, owner, kind, id)
			if err != nil {
				return err
			}
			if fresh.Revision != expected {
				return fault.Revision(expected, fresh.Revision, fresh)
			}
			created = fresh.CreatedAt
			_, err = tx.ExecContext(ctx, "UPDATE "+table+" SET title=?,description=?,"+column+"=?,revision=revision+1,updated_at=? WHERE owner_user_id=? AND id=? AND revision=?", input.Title, input.Description, string(content), stamp, owner, id, expected)
			if err != nil {
				return err
			}
		}
		if err := s.References.Record(ctx, tx, p, revision, false); err != nil {
			return err
		}
		result = LibraryRecord{ID: id, Title: input.Title, Description: input.Description, Revision: revision, CreatedAt: created, UpdatedAt: timestamp(stamp)}
		if kind == "templates" {
			result.Definition = content
		} else {
			result.Document = content
		}
		return operations.Record(ctx, tx, scope, result)
	})
	if err != nil {
		s.References.AbortOnError(err, p)
		return result, err
	}
	committed = true
	return result, s.deliver(ctx, p)
}
func intValue(value any) int {
	switch v := value.(type) {
	case json.Number:
		n, err := v.Int64()
		if err != nil {
			f, _ := v.Float64()
			return int(f)
		}
		return int(n)
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	}
	return 0
}
