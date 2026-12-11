package migration

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"sort"
	"strings"

	"github.com/future-props-lab/presentation-workshop/internal/document"
)

type selector struct {
	ctx                    context.Context
	owner, table, kind, id string
	historical, archived   bool
	owners                 map[string]string
	summary                SourceBusinessSummary
	yield                  func(SourceBusinessFact) error
	emitted                func(SourceBusinessFact)
}

func (s *selector) unresolved(code string) {
	for _, v := range s.summary.Unresolved {
		if v == code {
			return
		}
	}
	s.summary.Unresolved = append(s.summary.Unresolved, code)
}
func (s *selector) scope(kind, id string) error {
	if !sourceID(id) {
		return ErrSourceBusiness
	}
	s.kind, s.id = kind, id
	owner, present := s.owners[kind+":"+id]
	if present && owner != s.owner {
		return ErrSourceBusiness
	}
	s.archived = !present
	return nil
}
func (s *selector) emit(kind, id, field string, media []string) error {
	if id == "" {
		return nil
	}
	if !sourceID(id) || s.ctx.Err() != nil {
		return ErrSourceBusiness
	}
	f := SourceBusinessFact{OwnerID: s.owner, ResourceKind: s.kind, ResourceID: s.id, Kind: kind, ID: id, Table: s.table, Field: field, Historical: s.historical, Archived: s.archived, MediaKinds: append([]string(nil), media...)}
	if e := s.yield(f); e != nil {
		return e
	}
	s.emitted(f)
	s.summary.References++
	if kind != "asset" && kind != "resource" {
		s.summary.ExternalReferences++
	}
	if s.historical || s.archived {
		s.summary.HistoricalReferences++
	}
	return nil
}
func (s *selector) doc(raw []byte, field string, template bool) error {
	// Detect duplicate/malformed/budget-exceeding JSON before using the existing
	// provider document model; no migration-specific interpretation of elements.
	if _, e := decodeSourceJSON(raw); e != nil {
		return e
	}
	var d document.Document
	var e error
	if template {
		definition, err := document.NormalizeTemplate(raw)
		if err != nil {
			return ErrSourceBusiness
		}
		d, e = document.TemplateDocument(definition, "migration-template")
	} else {
		d, e = document.Normalize(raw)
	}
	if e != nil {
		return ErrSourceBusiness
	}
	references, e := d.References()
	if e != nil {
		return ErrSourceBusiness
	}
	ids := []string{}
	for id := range references {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		if e = s.emit("asset", id, field, references[id]); e != nil {
			return e
		}
	}
	// The template_id is provenance: its pinned snapshot is already interpreted.
	// It never grants access to a currently foreign or deleted template row.

	return nil
}
func sourceValue(row map[string]any, column string) (map[string]any, error) {
	if row[column] == nil {
		return map[string]any{}, nil
	}
	raw := sourceText(row[column])
	if len(raw) == 0 || len(raw) > maxSourceCell {
		return nil, ErrSourceBusiness
	}
	v, e := decodeSourceJSON([]byte(raw))
	if e != nil {
		return nil, e
	}
	return sourceObject(v)
}
func (s *selector) projectResult(m map[string]any, field, expected string) error {
	if len(m) == 0 {
		return nil
	}
	id, ok := m["id"].(string)
	if !ok || !sourceID(id) || expected != "" && id != expected {
		return ErrSourceBusiness
	}
	if e := s.scope("project", id); e != nil {
		return e
	}
	if m["document"] == nil {
		return ErrSourceBusiness
	}
	raw, e := json.Marshal(m["document"])
	if e != nil {
		return ErrSourceBusiness
	}
	return s.doc(raw, field+".document", false)
}
func (s *selector) row(row map[string]any) error {
	s.historical = true
	s.archived = false
	s.kind = ""
	s.id = ""
	switch s.table {
	case "presentation_projects", "presentation_examples", "presentation_templates":
		kind := "project"
		if s.table == "presentation_examples" {
			kind = "example"
		}
		if s.table == "presentation_templates" {
			kind = "template"
		}
		if e := s.scope(kind, sourceText(row["id"])); e != nil {
			return e
		}
		s.historical = false
		if e := s.emit("resource", s.id, "id", nil); e != nil {
			return e
		}
		field := "document"
		if kind == "template" {
			field = "definition"
		}
		return s.doc([]byte(sourceText(row[field])), field, kind == "template")
	case "project_operation_receipts":
		if sourceText(row["resource_kind"]) != "presentation" {
			s.unresolved("foreign_operation_namespace_archived")
			return nil
		}
		expected := sourceText(row["resource_id"])
		if e := s.scope("project", expected); e != nil {
			return e
		}
		decoded, decodeErr := operations.DecodeResult([]byte(sourceText(row["result"])))
		if decodeErr != nil {
			return ErrSourceBusiness
		}
		if operations.IsSessionResult(decoded) {
			return nil
		}
		row["result"] = string(decoded)
		m, e := sourceValue(row, "result")
		if e != nil {
			return e
		}
		if len(m) == 0 {
			return ErrSourceBusiness
		}
		return s.projectResult(m, "result", expected)
	case "presentation_import_batches":
		m, e := sourceValue(row, "result")
		if e != nil {
			return e
		}
		if e = s.projectResult(m, "result", ""); e != nil {
			return e
		}
		return s.emit("assets_archive_batch", sourceText(row["batch_id"]), "batch_id", nil)
	case "presentation_migration_receipts":
		_, e := sourceValue(row, "receipt")
		return e // hashes/counts; not originals or execution permission
	case "presentation_reference_mutations":
		m, e := sourceValue(row, "change")
		if e != nil {
			return e
		}
		if _, e = sourceValue(row, "delivered_result"); e != nil {
			return e
		}
		kind, _ := m["resource_kind"].(string)
		id, _ := m["resource_id"].(string)
		if kind == "project" || kind == "template" || kind == "example" {
			if e = s.scope(kind, id); e != nil {
				return e
			}
		} else {
			s.unresolved("reference_resource_scope_unknown")
		}
		allowed := map[string]bool{"request_id": true, "resource_kind": true, "resource_id": true, "expected_resource_revision": true, "asset_ids": true, "metadata_asset_ids": true, "carried_asset_ids": true}
		for key, v := range m {
			if !allowed[key] && v != nil {
				s.unresolved("reference_extension_unknown")
			}
		}
		for _, field := range []string{"asset_ids", "metadata_asset_ids", "carried_asset_ids"} {
			a, e := sourceArray(m[field])
			if e != nil {
				return e
			}
			for _, v := range a {
				id, ok := v.(string)
				if !ok {
					return ErrSourceBusiness
				}
				if e = s.emit("asset", id, "change."+field, nil); e != nil {
					return e
				}
			}
		}
		return s.emit("assets_reference_intent", sourceText(row["asset_intent_id"]), "asset_intent_id", nil)
	default:
		s.unresolved("known_table_unclassified")
	}
	return nil
}
func selectSourceBusiness(ctx context.Context, db *sql.DB, owner string, yield func(SourceBusinessFact) error) (SourceBusinessSummary, error) {
	known, e := validateSourceDatabase(ctx, db)
	if e != nil {
		return SourceBusinessSummary{}, sourceFailure("database_schema")
	}
	s := &selector{ctx: ctx, owner: owner, owners: map[string]string{}, summary: emptySourceSummary(), yield: yield}
	h := sha256.New()
	s.emitted = func(f SourceBusinessFact) { h.Write(factDigest(f)) }
	for kind, table := range map[string]string{"project": "presentation_projects", "template": "presentation_templates", "example": "presentation_examples"} {
		var bad int
		if db.QueryRowContext(ctx, "SELECT EXISTS(SELECT 1 FROM "+quote(table)+" WHERE length(CAST(id AS BLOB))>128 OR length(CAST(owner_user_id AS BLOB))>128)").Scan(&bad) != nil || bad != 0 {
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
		rows, e := db.QueryContext(ctx, "SELECT id,owner_user_id FROM "+quote(table)+" ORDER BY id")
		if e != nil {
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
		n := 0
		for rows.Next() {
			n++
			var id, account string
			if n > maxSourceIdentities || rows.Scan(&id, &account) != nil || !sourceID(id) || !sourceID(account) {
				rows.Close()
				return SourceBusinessSummary{}, ErrSourceBusiness
			}
			s.owners[kind+":"+id] = account
		}
		e = rows.Err()
		rows.Close()
		if e != nil {
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
	}
	rows, e := db.QueryContext(ctx, `SELECT name FROM sqlite_schema WHERE type='table' AND name NOT LIKE 'sqlite_%' AND name!='_fpl_service_schema' ORDER BY name`)
	if e != nil {
		return SourceBusinessSummary{}, ErrSourceBusiness
	}
	names := []string{}
	for rows.Next() {
		var n string
		if rows.Scan(&n) != nil || len(names) >= 1024 {
			rows.Close()
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
		names = append(names, n)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return SourceBusinessSummary{}, ErrSourceBusiness
	}
	var total int64
	for _, table := range names {
		var count int64
		if db.QueryRowContext(ctx, "SELECT count(*) FROM "+quote(table)).Scan(&count) != nil {
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
		total += count
		if total > maxSourceRows {
			return SourceBusinessSummary{}, ErrSourceBusiness
		}
		if !known[table] {
			s.summary.ArchiveTables[table] = count
			continue
		}
		s.table = table
		if e = s.scan(db); e != nil {
			return SourceBusinessSummary{}, sourceFailure("scan_" + table)
		}
	}
	sort.Strings(s.summary.Unresolved)
	s.summary.DatabaseReferencesComplete = len(s.summary.Unresolved) == 0
	s.summary.SHA256 = hex.EncodeToString(h.Sum(nil))
	return s.summary, nil
}
func (s *selector) scan(db *sql.DB) error {
	rows, e := db.QueryContext(s.ctx, "PRAGMA table_info("+quote(s.table)+")")
	if e != nil {
		return ErrSourceBusiness
	}
	names := []string{}
	for rows.Next() {
		var cid, nn, pk int
		var name, kind string
		var def any
		if rows.Scan(&cid, &name, &kind, &nn, &def, &pk) != nil {
			rows.Close()
			return ErrSourceBusiness
		}
		names = append(names, name)
	}
	e = rows.Err()
	rows.Close()
	if e != nil {
		return ErrSourceBusiness
	}
	checks, sizes := []string{}, []string{}
	for _, name := range names {
		checks = append(checks, "length(CAST("+quote(name)+" AS BLOB))>67108864")
		sizes = append(sizes, "coalesce(length(CAST("+quote(name)+" AS BLOB)),0)")
	}
	checks = append(checks, "("+strings.Join(sizes, "+")+")>134217728")
	var bad int
	if db.QueryRowContext(s.ctx, "SELECT EXISTS(SELECT 1 FROM "+quote(s.table)+" WHERE owner_user_id=? AND ("+strings.Join(checks, " OR ")+"))", s.owner).Scan(&bad) != nil || bad != 0 {
		return ErrSourceBusiness
	}
	rows, e = db.QueryContext(s.ctx, "SELECT * FROM "+quote(s.table)+" WHERE owner_user_id=? ORDER BY rowid", s.owner)
	if e != nil {
		return ErrSourceBusiness
	}
	defer rows.Close()
	for rows.Next() {
		values := make([]any, len(names))
		ptr := make([]any, len(names))
		for i := range values {
			ptr[i] = &values[i]
		}
		if rows.Scan(ptr...) != nil {
			return ErrSourceBusiness
		}
		row := map[string]any{}
		for i, name := range names {
			row[name] = values[i]
		}
		s.summary.Rows[s.table]++
		if e = s.row(row); e != nil {
			return e
		}
	}
	if rows.Err() != nil {
		return ErrSourceBusiness
	}
	return nil
}
