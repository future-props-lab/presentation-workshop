package migration

// Source contract: ef9839797833729c62b7e01eadba1ae323ec03dd, Presentation's four
// frozen migrations/seven business tables. Core sourcebusiness.Reader alone
// owns manifest/file/NOFOLLOW/temp FD mechanics; this provider only interprets
// a verified read-only database, checks exact ledger/columns/FKs and integrity.
//
// presentation_projects.document, presentation_examples.document and
// presentation_templates.definition use the existing document.Normalize /
// NormalizeTemplate -> TemplateDocument -> References implementation. It mirrors
// Source business/asset_references.py:document_references and
// business/templates/schema.py:effective_template / library.py:template_document:
// all slide originals, archived image_asset_id, slide reference/background,
// hidden element originals/paint/poster, original AND effective pinned template
// global/layout/default scenes, layout backgrounds and fixed assets survive.
// Render-only filtering is not used. A pinned template_id is provenance, never
// permission to read another account's current library row.
//
// presentation_import_batches.result is Source PresentationProjectOut; select
// its id/document and retain its Assets archive batch even when unpublished.
// project_operation_receipts of resource_kind=presentation contain the entire
// historical ProjectRecord document; result.id must equal resource_id. A missing
// current project is archived history, not a fabricated current FK. A current
// project belonging to a different owner is refused. Other resource namespaces
// remain an explicit unresolved archive, never scanned for arbitrary UUIDs.
// Source: business/imports.py and business/migration_operations.py.
//
// presentation_reference_mutations retain project/template/example scopes,
// explicit asset_ids/metadata_asset_ids/carried_asset_ids and asset_intent_id.
// Deleted resources receive Archived=true. authority and delivered_result are
// preserved by the full source database; authority is never interpreted/yielded,
// delivered_result is typed outcome/revision metadata, not a new resource grant.
// Unknown non-null extensions/scope are unresolved. Source: business/assets.py,
// business/templates/library.py and media/clients/reference_mutations.py.
// presentation_migration_receipts.receipt is batch checksum/count metadata only.
//
// Unknown tables are counted only in global ArchiveTables; their row content is
// never emitted into an owner's plan. All status/time/revision/title/template
// and original JSON values stay unchanged in the Root-owned whole database
// staging. This selector does not rewrite, copy, ZIP-export, publish or execute.
//
// SourceAttested requires the entire Core Reader to return successfully after
// the callback. DatabaseReferencesComplete covers only this known schema;
// BundleComplete is always false until provider-owned original/history Assets,
// archive/derived sidefiles, identity and full-account gates are reconciled.
// Fact counts include occurrences, not distinct/copied assets. Every yield is
// private/provisional until successful return; JSON/fmt cannot disclose it.
//
// Limits: 2 GiB database; 64 MiB raw JSON/cell (matching document.Normalize's
// escaped Source input allowance, whose canonical document limit is 8 MiB),
// 128 MiB row, 4,194,304 JSON nodes/depth 64, 100,000 IDs per current-resource index,
// 1,000,000 rows and 1,024 tables. Over-limit fails; never truncate.
// Tests use real synthetic old SQLite + public Reader, current/deleted/unpublished
// scopes, cross-owner failures, bad ledger/schema/JSON, SHA/WAL/cancel/path drift,
// and pinned pure Source reference/effective-template functions. Full DTO
// validation remains the existing internal/document golden suite; no real-source
// body, original, key, account or target is used here.
