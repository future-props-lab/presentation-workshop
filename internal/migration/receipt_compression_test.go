package migration

import (
	"context"
	"github.com/future-props-lab/fpl-core/packages/go/apphost/operations"
	"strings"
	"testing"
)

func TestCompressedHistoricalReceiptRetainsOriginalReferences(t *testing.T) {
	q, db := sourceFixture(t)
	presentationRows(t, db)
	doc := docValue("history-image")
	doc["slides"].([]any)[0].(map[string]any)["notes"] = strings.Repeat("history", 2000)
	raw := []byte(rawJSON(t, map[string]any{"id": "deleted-project", "document": doc}))
	stored, e := operations.EncodeResult(raw)
	if e != nil || len(stored) >= len(raw) {
		t.Fatal(e)
	}
	sourceSQL(t, db, `UPDATE project_operation_receipts SET result=?`, string(stored))
	q = freezeFixture(t, q, db)
	found := false
	_, e = ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(f SourceBusinessFact) error {
		if f.ID == "history-image" {
			found = true
		}
		return nil
	})
	if e != nil || !found {
		t.Fatal("compressed history lost original", e)
	}
}

func TestExpiredHistoricalResultPreservesCurrentDocumentReferences(t *testing.T) {
	q, db := sourceFixture(t)
	presentationRows(t, db)
	marker := `{"__fpl_go_receipt__":{"schema_version":2,"state":"completed","result_sha256":"` + strings.Repeat("a", 64) + `"}}`
	sourceSQL(t, db, `UPDATE project_operation_receipts SET result=?`, marker)
	q = freezeFixture(t, q, db)
	found := map[string]bool{}
	_, e := ReadSourceBusiness(context.Background(), SourceBusinessReader(), q, "owner-a", func(f SourceBusinessFact) error { found[f.ID] = true; return nil })
	if e != nil || found["history-image"] || !found["current-image"] {
		t.Fatal("retired result corrupted current originals", e)
	}
}
