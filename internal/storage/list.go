package storage

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/textutil"
	"github.com/future-props-lab/presentation-workshop/internal/document"
)

type Summary struct {
	ID         string          `json:"id"`
	Title      string          `json:"title"`
	Revision   int64           `json:"revision"`
	UpdatedAt  string          `json:"updated_at"`
	SlideCount int             `json:"slide_count"`
	FirstSlide json.RawMessage `json:"first_slide"`
	Width      int             `json:"width"`
	Height     int             `json:"height"`
}
type List struct {
	Items []Summary `json:"items"`
	Total int64     `json:"total"`
}

func search(value string) string {
	return "%" + strings.NewReplacer(`\`, `\\`, "%", `\%`, "_", `\_`).Replace(textutil.Trim(value)) + "%"
}
func (s *Store) List(ctx context.Context, owner, query string, offset, limit int) (List, error) {
	result := List{Items: []Summary{}}
	if offset < 0 || limit < 1 || limit > 100 || utf8.RuneCountInString(query) > 120 {
		return result, fault.New(422, "validation_error", "文稿分页或查询参数无效")
	}
	if err := s.db.QueryRowContext(ctx, `SELECT count(*) FROM presentation_projects WHERE owner_user_id=? AND title LIKE ? ESCAPE '\'`, owner, search(query)).Scan(&result.Total); err != nil {
		return result, err
	}
	// Card projection reads one complete slide and only other pages' chapter identity, matching template TOC semantics.
	rows, err := s.db.QueryContext(ctx, `SELECT p.id,p.title,p.revision,CAST(p.updated_at AS TEXT),
 json_array_length(p.document,'$.slides'),json_extract(p.document,'$.slides[0]'),
 coalesce(json_extract(p.document,'$.width'),1280),coalesce(json_extract(p.document,'$.height'),720),
 json_extract(p.document,'$.template'),json_extract(p.document,'$.template_overrides'),json_extract(p.document,'$.chapters'),
 (SELECT json_group_array(json_object('id',json_extract(page.value,'$.id'),'chapter_id',json_extract(page.value,'$.chapter_id'))) FROM json_each(p.document,'$.slides') page)
 FROM presentation_projects p WHERE owner_user_id=? AND title LIKE ? ESCAPE '\' ORDER BY updated_at DESC,id LIMIT ? OFFSET ?`, owner, search(query), limit, offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	for rows.Next() {
		var item Summary
		var first, semantics string
		var template, overrides, chapters *string
		if err := rows.Scan(&item.ID, &item.Title, &item.Revision, &item.UpdatedAt, &item.SlideCount, &first, &item.Width, &item.Height, &template, &overrides, &chapters, &semantics); err != nil {
			return result, err
		}
		item.UpdatedAt = timestamp(item.UpdatedAt)
		if template == nil || *template == "null" {
			slide, err := document.NormalizeSlide([]byte(first))
			if err != nil {
				return result, err
			}
			item.FirstSlide, err = json.Marshal(slide)
			if err != nil {
				return result, err
			}
		} else {
			var binding map[string]any
			if err := json.Unmarshal([]byte(*template), &binding); err != nil {
				return result, err
			}
			version := 4
			if snapshot, ok := binding["snapshot"].(map[string]any); ok && snapshot["version"] == float64(2) {
				version = 5
			}
			var pages []map[string]any
			if err := json.Unmarshal([]byte(semantics), &pages); err != nil {
				return result, err
			}
			for _, page := range pages {
				page["background"] = "#FFFFFF"
				page["notes"] = ""
				page["elements"] = []any{}
			}
			if len(pages) == 0 {
				return result, fault.New(409, "invalid_document", "文稿缺少封面页")
			}
			var page map[string]any
			if err := json.Unmarshal([]byte(first), &page); err != nil {
				return result, err
			}
			pages[0] = page
			body := map[string]any{"version": version, "width": item.Width, "height": item.Height, "slides": pages, "template": json.RawMessage(*template), "template_overrides": map[string]any{}, "chapters": []any{}}
			if overrides != nil && *overrides != "null" {
				body["template_overrides"] = json.RawMessage(*overrides)
			}
			if chapters != nil && *chapters != "null" {
				body["chapters"] = json.RawMessage(*chapters)
			}
			raw, err := json.Marshal(body)
			if err != nil {
				return result, err
			}
			doc, err := document.Normalize(raw)
			if err != nil {
				return result, err
			}
			expanded, _, err := doc.Resolve()
			if err != nil {
				return result, err
			}
			slides, _ := expanded.Value["slides"].([]any)
			item.FirstSlide, err = json.Marshal(slides[0])
			if err != nil {
				return result, err
			}
		}
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}
