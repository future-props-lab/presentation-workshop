package transfer

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/presentation-workshop/internal/document"
	"github.com/future-props-lab/presentation-workshop/internal/exchange"
	"github.com/future-props-lab/presentation-workshop/internal/model"
)

type memoryRepository struct {
	doc                                    document.Document
	revision                               int64
	reads, assetReads, validations, writes int
	onValidate                             func()
	onImport                               func()
	owner, request                         string
	allowLossy                             bool
}

func (m *memoryRepository) Snapshot(_ context.Context, owner, project string, revision int64) (model.Project, document.Document, error) {
	m.reads++
	if owner != "owner" || project != "project" {
		return model.Project{}, document.Document{}, fault.New(404, "not_found", "missing")
	}
	if revision != m.revision {
		return model.Project{}, document.Document{}, fault.Revision(revision, m.revision, nil)
	}
	raw, _ := m.doc.JSON()
	return model.Project{ID: project, Title: "Synthetic presentation", Revision: m.revision, Document: raw}, m.doc, nil
}
func (m *memoryRepository) CollectExportAssets(_ context.Context, owner string, doc document.Document, selected []string) (map[string]exchange.File, error) {
	m.assetReads++
	if owner != "owner" {
		return nil, errors.New("wrong asset owner")
	}
	return map[string]exchange.File{}, nil
}
func (m *memoryRepository) ValidateImportPreview(_ context.Context, owner string, parsed exchange.Parsed) error {
	m.validations++
	if owner != "owner" {
		return errors.New("wrong preview owner")
	}
	if m.onValidate != nil {
		m.onValidate()
	}
	return nil
}
func (m *memoryRepository) ImportAuthorized(_ context.Context, owner, request string, parsed exchange.Parsed, allowLossy bool, authorize func() error) (model.Project, error) {
	if m.onImport != nil {
		m.onImport()
	}
	if err := authorize(); err != nil {
		return model.Project{}, err
	}
	m.writes++
	m.owner, m.request, m.allowLossy = owner, request, allowLossy
	return model.Project{ID: "independent-import", Title: parsed.Title, Document: parsed.Document}, nil
}

type memoryCodec struct {
	encodes, decodes int
	onEncode         func()
	fail             error
	parsed           exchange.Parsed
}

func (c *memoryCodec) Decode(context.Context, string, []byte) (exchange.Parsed, error) {
	c.decodes++
	return c.parsed, c.fail
}
func (c *memoryCodec) Encode(_ context.Context, doc document.Document, files map[string]exchange.File) ([]byte, error) {
	c.encodes++
	if c.onEncode != nil {
		c.onEncode()
	}
	if c.fail != nil {
		return nil, c.fail
	}
	return []byte("synthetic-converted-file"), nil
}
func fixture(t *testing.T) (*memoryRepository, *memoryCodec, *Service) {
	t.Helper()
	doc, err := document.Normalize([]byte(`{"version":3,"width":1280,"height":720,"slides":[{"id":"one","background":"#FFFFFF","notes":"Keep notes","elements":[]}]}`))
	if err != nil {
		t.Fatal(err)
	}
	repo := &memoryRepository{doc: doc, revision: 4}
	codec := &memoryCodec{}
	return repo, codec, New(repo, codec)
}
func allowed(context.Context) error { return nil }

func TestExportsUseReplaceablePortsAndPreserveEditablePackage(t *testing.T) {
	repo, codec, service := fixture(t)
	ctx := context.Background()
	raw, mime, err := service.Export(ctx, "owner", "project", 4, "json", allowed)
	if err != nil || mime != "application/json" {
		t.Fatal(err)
	}
	var output struct {
		Title    string
		Document json.RawMessage
	}
	if json.Unmarshal(raw, &output) != nil || output.Title != "Synthetic presentation" || codec.encodes != 0 || repo.assetReads != 0 {
		t.Fatal("native JSON unexpectedly needs an engine or originals")
	}
	raw, mime, err = service.Export(ctx, "owner", "project", 4, "fplppt", allowed)
	if err != nil || mime != "application/zip" {
		t.Fatal(err)
	}
	parsed, err := exchange.Native("roundtrip.fplppt", raw)
	if err != nil || parsed.Title != "Synthetic presentation" {
		t.Fatal("editable native package roundtrip", err)
	}
	var doc map[string]any
	json.Unmarshal(parsed.Document, &doc)
	if doc["slides"].([]any)[0].(map[string]any)["notes"] != "Keep notes" {
		t.Fatal("editable notes lost")
	}
	raw, mime, err = service.Export(ctx, "owner", "project", 4, "pptx", allowed)
	if err != nil || mime != "application/vnd.openxmlformats-officedocument.presentationml.presentation" || string(raw) != "synthetic-converted-file" || codec.encodes != 1 || repo.assetReads != 2 {
		t.Fatal("replaceable format adapter", err)
	}
	if _, _, err := service.Export(ctx, "owner", "project", 3, "pptx", allowed); err == nil || codec.encodes != 1 {
		t.Fatal("stale snapshot reached expensive conversion")
	}
	if _, _, err := service.Export(ctx, "other", "project", 4, "pptx", allowed); err == nil || codec.encodes != 1 {
		t.Fatal("foreign snapshot reached conversion")
	}
	if repo.writes != 0 {
		t.Fatal("export performed a business write")
	}
}
func TestConversionRevocationAndFailurePublishNoOutputOrRetry(t *testing.T) {
	repo, codec, service := fixture(t)
	revoked := false
	codec.onEncode = func() { revoked = true }
	authorize := func(context.Context) error {
		if revoked {
			return fault.New(401, "unauthorized", "ended")
		}
		return nil
	}
	raw, mime, err := service.Export(context.Background(), "owner", "project", 4, "pptx", authorize)
	if err == nil || raw != nil || mime != "" || codec.encodes != 1 || repo.writes != 0 {
		t.Fatal("conversion output escaped after revocation")
	}
	codec.fail = errors.New("synthetic codec failure")
	codec.onEncode = nil
	if raw, _, err := service.Export(context.Background(), "owner", "project", 4, "pptx", allowed); err == nil || raw != nil || codec.encodes != 2 {
		t.Fatal("failed conversion replayed or published bytes")
	}
	if raw, _, err := service.Export(context.Background(), "owner", "project", 4, "json", nil); err == nil || raw != nil {
		t.Fatal("export without live authority succeeded")
	}
}
func TestImportDecodingAndPublicationHaveSeparatePorts(t *testing.T) {
	repo, codec, service := fixture(t)
	doc, _ := repo.doc.JSON()
	input, _ := json.Marshal(map[string]any{"title": "Imported", "document": json.RawMessage(doc)})
	parsed, err := service.DecodeImport(context.Background(), "native.json", input)
	if err != nil || codec.decodes != 0 || parsed.SourceSHA == "" || repo.writes != 0 {
		t.Fatal("native decoding touched engine or business", err)
	}
	codec.parsed = parsed
	if _, err := service.DecodeImport(context.Background(), "original.PPTX", []byte("private-format-fixture")); err != nil || codec.decodes != 1 || repo.writes != 0 {
		t.Fatal("format decoding port", err)
	}
	if err := service.PreviewImport(context.Background(), "owner", parsed, allowed); err != nil || repo.validations != 1 || repo.writes != 0 {
		t.Fatal("read-only preview", err)
	}
	result, err := service.Import(context.Background(), "owner", "original-request", parsed, true, allowed)
	if err != nil || result.ID != "independent-import" || repo.writes != 1 || repo.request != "original-request" || repo.owner != "owner" || !repo.allowLossy {
		t.Fatal("publication changed identity, request or confirmation", err)
	}
}
func TestPreviewAndStagedImportRecheckAuthorityBeforePublication(t *testing.T) {
	repo, _, service := fixture(t)
	revoked := false
	authorize := func(context.Context) error {
		if revoked {
			return fault.New(401, "unauthorized", "ended")
		}
		return nil
	}
	repo.onValidate = func() { revoked = true }
	if err := service.PreviewImport(context.Background(), "owner", exchange.Parsed{}, authorize); err == nil {
		t.Fatal("preview returned after authorization ended")
	}
	revoked = false
	repo.onImport = func() { revoked = true }
	if _, err := service.Import(context.Background(), "owner", "once", exchange.Parsed{}, false, authorize); err == nil || repo.writes != 0 {
		t.Fatal("staged publication skipped final authority check")
	}
	cancelled, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := service.DecodeImport(cancelled, "original.pptx", []byte("fixture")); !errors.Is(err, context.Canceled) {
		t.Fatal("cancelled decoding issued work")
	}
}
