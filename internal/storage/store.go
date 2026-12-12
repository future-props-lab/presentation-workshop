// Package storage owns the Presentation database and transaction boundaries.
package storage

import (
	"context"
	"database/sql"
	"time"
	"unicode/utf8"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/retention"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/model"
)

type Store struct {
	db            *sql.DB
	Assets        *assets.Store
	References    *retention.Source
	importGate    chan struct{}
	projectWrites operations.ProjectWrites
}

func New(db *sql.DB, files *assets.Store, refs *retention.Source) *Store {
	return &Store{db: db, Assets: files, References: refs, importGate: make(chan struct{}, 1)}
}

// Project remains an alias for callers while application values live outside
// the persistence adapter. No database or HTTP type enters use-case ports.
type Project = model.Project
type query interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func timestamp(value string) string {
	for _, layout := range []string{time.RFC3339Nano, "2006-01-02 15:04:05.999999999", "2006-01-02T15:04:05.999999999"} {
		if v, err := time.Parse(layout, value); err == nil {
			return v.UTC().Format("2006-01-02T15:04:05.000000Z")
		}
	}
	return value
}
func now() string {
	return time.Now().UTC().Truncate(time.Microsecond).Format("2006-01-02 15:04:05.000000")
}
func title(value string) error {
	if utf8.RuneCountInString(value) < 1 || utf8.RuneCountInString(value) > 120 {
		return fault.New(422, "validation_error", "文稿名称长度必须为 1 到 120 个字符")
	}
	return nil
}
func load(ctx context.Context, q query, owner, id string) (Project, document.Document, error) {
	var p Project
	var raw string
	err := q.QueryRowContext(ctx, "SELECT id,title,document,revision,CAST(created_at AS TEXT),CAST(updated_at AS TEXT) FROM presentation_projects WHERE owner_user_id=? AND id=?", owner, id).Scan(&p.ID, &p.Title, &raw, &p.Revision, &p.CreatedAt, &p.UpdatedAt)
	if err == sql.ErrNoRows {
		return p, document.Document{}, fault.New(404, "not_found", "演示文稿不存在")
	}
	if err != nil {
		return p, document.Document{}, err
	}
	doc, err := document.Normalize([]byte(raw))
	if err != nil {
		return p, doc, err
	}
	p.Document, err = doc.JSON()
	p.CreatedAt = timestamp(p.CreatedAt)
	p.UpdatedAt = timestamp(p.UpdatedAt)
	return p, doc, err
}
func (s *Store) Get(ctx context.Context, owner, id string) (Project, error) {
	p, _, err := load(ctx, s.db, owner, id)
	return p, err
}
func (s *Store) templateSources(ctx context.Context, owner string, doc document.Document) error {
	targets := []map[string]any{}
	if binding, ok := doc.Value["template"].(map[string]any); ok {
		targets = append(targets, binding)
	}
	slides, _ := doc.Value["slides"].([]any)
	for _, value := range slides {
		slide, _ := value.(map[string]any)
		if layout, ok := slide["layout_source"].(map[string]any); ok {
			targets = append(targets, layout)
		}
	}
	for _, target := range targets {
		id, _ := target["template_id"].(string)
		if id == "" {
			continue
		}
		var count int
		if err := s.db.QueryRowContext(ctx, "SELECT count(*) FROM presentation_templates WHERE owner_user_id=? AND id=?", owner, id).Scan(&count); err != nil {
			return err
		}
		if count == 0 {
			target["template_id"] = nil
		}
	}
	return nil
}
