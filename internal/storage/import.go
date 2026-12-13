package storage

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"time"

	"github.com/future-props-lab/fpl-core/packages/go/apphost/assets"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/sqlite"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
	"github.com/google/uuid"
)

func importIDs(owner, request string) (assets.ArchiveKey, string) {
	sum := sha256.Sum256([]byte("presentation-import-batch\x00" + owner + "\x00" + request))
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-import-project\x00"+owner+"\x00"+request))
	id[6] = (id[6] & 0x0f) | 0x40
	return assets.ArchiveKey{BatchID: hex.EncodeToString(sum[:16])}, id.String()
}
func (s *Store) ValidateImportPreview(ctx context.Context, owner string, parsed exchange.Parsed) error {
	doc, err := document.Normalize(parsed.Document)
	if err != nil {
		return err
	}
	staged := map[string]assets.Asset{}
	contents := map[string][]byte{}
	for id, file := range parsed.Assets {
		kind := "image"
		if strings.HasPrefix(file.MIME, "audio/") {
			kind = "audio"
		}
		if strings.HasPrefix(file.MIME, "video/") {
			kind = "video"
		}
		staged[id] = assets.Asset{ID: id, OwnerID: owner, Kind: kind, MIMEType: file.MIME, ByteSize: int64(len(file.Content))}
		contents[id] = file.Content
	}
	_, err = s.validateStagedAssets(ctx, owner, doc, staged, contents)
	return err
}

func (s *Store) ImportAuthorized(ctx context.Context, owner, request string, parsed exchange.Parsed, allowLossy bool, authorize func() error) (result Project, err error) {
	if authorize == nil {
		return result, fault.New(503, "core_identity_unavailable", "文稿导入缺少当前账号授权")
	}
	refresh := func(context.Context) error { return authorize() }
	select {
	case s.importGate <- struct{}{}:
		defer func() { <-s.importGate }()
	case <-ctx.Done():
		return result, ctx.Err()
	}
	if len(parsed.Issues) > 0 && !allowLossy {
		return result, fault.New(422, "conversion_confirmation_required", "请先预览并确认转换差异")
	}
	if len(parsed.SourceSHA) != 64 {
		return result, fault.New(422, "invalid_import", "导入来源摘要无效")
	}
	key, projectID := importIDs(owner, request)
	key.SourceSHA = parsed.SourceSHA
	hash, err := fingerprint(map[string]any{"source_sha256": parsed.SourceSHA, "allow_lossy": allowLossy})
	if err != nil {
		return result, err
	}
	scope := operations.Scope{Owner: owner, Kind: "presentation-import", Resource: projectID, Request: request, Fingerprint: hash}
	read := operations.AuthorizedReplay(ctx, scope, refresh, replayProject)
	if saved, found, err := read(s.db); found || err != nil {
		return saved, err
	}
	if err := operations.Reserve(ctx, s.db, scope); err != nil {
		return result, err
	}
	doc, err := document.Normalize(parsed.Document)
	if err != nil {
		return result, err
	}
	if err := title(parsed.Title); err != nil {
		return result, err
	}
	references, err := doc.AssetIDs()
	if err != nil {
		return result, err
	}
	files := []string{}
	for _, id := range references {
		if _, found := parsed.Assets[id]; found {
			files = append(files, id)
		}
	}
	slices.Sort(files)
	if len(files) == 0 {
		imported, err := doc.RemapImport(projectID, nil)
		if err != nil {
			return result, err
		}
		raw, err := imported.JSON()
		if err != nil {
			return result, err
		}
		// No private files need two-store publication. The normal project operation
		// already commits its document, reference outcome and creation receipt once.
		result, err = s.Create(ctx, owner, "import-"+projectID, parsed.Title, raw, refresh)
		if err != nil {
			return result, err
		}
		err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
			if err := requireProject(ctx, tx, owner, result.ID); err != nil {
				return err
			}
			if err := operations.Record(ctx, tx, scope, result); err != nil {
				return err
			}
			return authorize()
		})
		if err != nil {
			return Project{}, err
		}
		if err := authorize(); err != nil {
			return Project{}, err
		}
		return result, nil
	}
	state := ""
	stamp := ""
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var source string
		err := tx.QueryRowContext(ctx, "SELECT source_sha256,state,CAST(updated_at AS TEXT) FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=?", owner, key.BatchID).Scan(&source, &state, &stamp)
		if err == nil {
			if source != key.SourceSHA {
				return fault.New(409, "idempotency_conflict", "同一导入编号不能用于不同文件")
			}
			return nil
		}
		if err != sql.ErrNoRows {
			return err
		}
		var active int
		if err := tx.QueryRowContext(ctx, "SELECT count(*) FROM presentation_import_batches WHERE owner_user_id=? AND source_sha256=? AND state IN ('staging','commit')", owner, key.SourceSHA).Scan(&active); err != nil {
			return err
		}
		if active != 0 {
			return fault.New(409, "archive_pending", "同一文稿已在导入，请核对原导入回执")
		}
		stamp = now()
		err = operations.RequireProjectInsert(tx.ExecContext(ctx, "INSERT INTO presentation_import_batches(owner_user_id,batch_id,source_sha256,state,updated_at) VALUES(?,?,?,'staging',?)", owner, key.BatchID, key.SourceSHA, stamp))
		state = "staging"
		return err
	})
	if err != nil {
		return result, err
	}
	if state == "commit" || state == "published" {
		// Finish an already durable decision even if the requester has
		// since lost access. Only an authorized caller can read its result.
		saved, err := s.deliverImport(ctx, owner, key)
		if denied := authorize(); denied != nil {
			return Project{}, denied
		}
		return saved, err
	}
	if state != "staging" {
		return result, fault.New(409, "import_aborted", "原导入已终止，请保留文件并开始新的导入")
	}
	// Only an explicit user retry re-enters staging. Startup recovery aborts
	// unfinished staging, and never repeats a decoding/model/business request.
	defer func() {
		if err != nil {
			s.abortImport(owner, key)
		}
	}()
	identities := map[string]string{}
	staged := map[string]assets.Asset{}
	contents := map[string][]byte{}
	fileKeys := []assets.ArchiveFileKey{}
	for ordinal, id := range files {
		file := parsed.Assets[id]
		sum := sha256.Sum256(file.Content)
		description := assets.ArchiveDescription{Filename: file.Filename, MIME: file.MIME, Bytes: int64(len(file.Content)), SHA: hex.EncodeToString(sum[:])}
		row, err := s.Assets.StagePresentationArchive(ctx, owner, key, ordinal, description, file.Content)
		if err != nil {
			return result, err
		}
		identities[id] = row.ID
		staged[row.ID] = row
		contents[row.ID] = file.Content
		descriptor, err := description.Fingerprint()
		if err != nil {
			return result, err
		}
		fileKeys = append(fileKeys, assets.ArchiveFileKey{Ordinal: ordinal, DescriptorSHA: descriptor})
	}
	imported, err := doc.RemapImport(projectID, identities)
	if err != nil {
		return result, err
	}
	wanted, err := s.validateStagedAssets(ctx, owner, imported, staged, contents)
	if err != nil {
		return result, err
	}
	manifest := assets.PresentationManifest{ProjectID: projectID, Files: fileKeys, Assets: wanted}
	digest, err := manifest.Fingerprint()
	if err != nil {
		return result, err
	}
	if _, err := s.Assets.SealPresentationArchive(ctx, owner, key, manifest); err != nil {
		return result, err
	}
	if err := authorize(); err != nil {
		return result, err
	}
	raw, err := imported.JSON()
	if err != nil {
		return result, err
	}
	result = Project{ID: projectID, Title: parsed.Title, Document: raw, CreatedAt: timestamp(stamp), UpdatedAt: timestamp(stamp)}
	body, err := json.Marshal(result)
	if err != nil {
		return result, err
	}
	err = sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var current string
		if err := tx.QueryRowContext(ctx, "SELECT state FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=? AND source_sha256=?", owner, key.BatchID, key.SourceSHA).Scan(&current); err != nil {
			return err
		}
		if current == "commit" || current == "published" {
			return nil
		}
		if current != "staging" {
			return fault.New(409, "archive_pending", "归档源状态已变化")
		}
		if err := operations.RequireProjectUpdate(tx.ExecContext(ctx, "UPDATE presentation_import_batches SET state='commit',manifest_sha256=?,result=?,updated_at=? WHERE owner_user_id=? AND batch_id=? AND state='staging'", digest, string(body), now(), owner, key.BatchID)); err != nil {
			return err
		}
		return authorize()
	})
	if err != nil {
		return result, err
	}
	result, err = s.deliverImport(ctx, owner, key)
	if denied := authorize(); denied != nil {
		return Project{}, denied
	}
	return result, err
}

func (s *Store) abortImport(owner string, key assets.ArchiveKey) error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	// Never reverse a commit, including one whose acknowledgement was lost.
	err := sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		_, err := tx.ExecContext(ctx, "UPDATE presentation_import_batches SET state='abort',updated_at=? WHERE owner_user_id=? AND batch_id=? AND source_sha256=? AND state='staging'", now(), owner, key.BatchID, key.SourceSHA)
		return err
	})
	if err != nil {
		return err
	}
	var state string
	if err := s.db.QueryRowContext(ctx, "SELECT state FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=? AND source_sha256=?", owner, key.BatchID, key.SourceSHA).Scan(&state); err != nil {
		return err
	}
	if state != "abort" {
		return nil
	}
	_, err = s.deliverImport(ctx, owner, key)
	return err
}

func (s *Store) deliverImport(ctx context.Context, owner string, key assets.ArchiveKey) (Project, error) {
	var result Project
	var state string
	var digest, raw sql.NullString
	if err := s.db.QueryRowContext(ctx, "SELECT state,manifest_sha256,result FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=? AND source_sha256=?", owner, key.BatchID, key.SourceSHA).Scan(&state, &digest, &raw); err != nil {
		return result, err
	}
	if state == "staging" {
		return result, fault.New(409, "archive_pending", "归档批次尚未提交")
	}
	if state == "discarded" {
		return result, nil
	}
	if state == "commit" || state == "published" {
		if !raw.Valid || json.Unmarshal([]byte(raw.String), &result) != nil || result.ID == "" {
			return result, errors.New("归档源结果无效")
		}
		if _, err := document.Normalize(result.Document); err != nil {
			return result, err
		}
	}
	if state == "published" {
		// A legacy source journal can predate project receipts. A completed
		// publication does not prove the project is still available.
		if err := requireProject(ctx, s.db, owner, result.ID); err != nil {
			return Project{}, err
		}
		return result, nil
	}
	if state != "commit" && state != "abort" {
		return result, errors.New("归档源状态无效")
	}
	// Delivery can resume on a different SQLite connection from Reserve.
	// Prepare only TEMP storage, retaining the existing request identity.
	if state == "commit" {
		if err := operations.PrepareSession(ctx, s.db); err != nil {
			return result, err
		}
	}
	if _, err := s.Assets.SettlePresentationArchive(ctx, owner, key, state == "commit", digest.String); err != nil {
		return result, fault.New(503, "archive_pending", "归档已保存，等待素材结算")
	}
	err := sqlite.Transaction(ctx, s.db, func(tx *sql.Tx) error {
		var fresh string
		if err := tx.QueryRowContext(ctx, "SELECT state FROM presentation_import_batches WHERE owner_user_id=? AND batch_id=? AND source_sha256=?", owner, key.BatchID, key.SourceSHA).Scan(&fresh); err != nil {
			return err
		}
		if fresh == "published" || fresh == "discarded" {
			return nil
		}
		if fresh != state {
			return fault.New(409, "archive_pending", "归档源结果已变化")
		}
		target := "discarded"
		if state == "commit" {
			target = "published"
			if err := operations.RequireProjectInsert(tx.ExecContext(ctx, "INSERT INTO presentation_projects(id,owner_user_id,title,document,revision,created_at,updated_at) VALUES(?,?,?,?,0,?,?)", result.ID, owner, result.Title, string(result.Document), result.CreatedAt, result.UpdatedAt)); err != nil {
				return err
			}
			// New Go receipts are completed in this same publication transaction. Old
			// source journals have no such receipt and remain fully readable.
			rows, err := tx.QueryContext(ctx, "SELECT request_id,fingerprint FROM project_operation_receipts WHERE owner_user_id=? AND resource_kind='presentation-import' AND resource_id=?", owner, result.ID)
			if err != nil {
				return err
			}
			scopes := []operations.Scope{}
			for rows.Next() {
				var request, hash string
				if err := rows.Scan(&request, &hash); err != nil {
					rows.Close()
					return err
				}
				scopes = append(scopes, operations.Scope{Owner: owner, Kind: "presentation-import", Resource: result.ID, Request: request, Fingerprint: hash})
			}
			err = rows.Err()
			rows.Close()
			if err != nil {
				return err
			}
			for _, scope := range scopes {
				if err := operations.Record(ctx, tx, scope, result); err != nil {
					return err
				}
			}
		}
		return operations.RequireProjectUpdate(tx.ExecContext(ctx, "UPDATE presentation_import_batches SET state=?,updated_at=? WHERE owner_user_id=? AND batch_id=? AND state=?", target, now(), owner, key.BatchID, state))
	})
	return result, err
}

// RecoverImportsExclusive is called only under the application's lifetime OS
// lock. Prior-process staging cannot still commit. Durable decisions are merely
// delivered; old unknown paid work and parsing requests are never replayed.
func (s *Store) RecoverImportsExclusive(ctx context.Context) error {
	rows, err := s.db.QueryContext(ctx, "SELECT owner_user_id,batch_id,source_sha256,state FROM presentation_import_batches WHERE state IN ('staging','commit','abort') ORDER BY updated_at")
	if err != nil {
		return err
	}
	type pending struct {
		owner string
		key   assets.ArchiveKey
		state string
	}
	items := []pending{}
	for rows.Next() {
		var item pending
		if err := rows.Scan(&item.owner, &item.key.BatchID, &item.key.SourceSHA, &item.state); err != nil {
			rows.Close()
			return err
		}
		items = append(items, item)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.state == "staging" {
			if err := s.abortImport(item.owner, item.key); err != nil {
				return err
			}
		} else {
			if _, err := s.deliverImport(ctx, item.owner, item.key); err != nil {
				return err
			}
		}
	}
	return nil
}
