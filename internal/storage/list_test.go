package storage

import (
	"context"
	"encoding/json"
	"testing"
)

func TestProjectCardProjectionKeepsTenantSearchAndPinnedTemplate(t *testing.T) {
	store, _, _ := fixture(t)
	ctx := context.Background()
	plain, err := store.Create(ctx, "owner", "plain", "Literal %_ title", json.RawMessage(emptyDocument), allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	template := json.RawMessage(`{"version":4,"width":1280,"height":720,"template":{"name":"Synthetic","snapshot":{}},"slides":[{"id":"slide","background":"#FFFFFF","notes":"","elements":[],"title":"Pinned title"}]}`)
	pinned, err := store.Create(ctx, "owner", "pinned", "Template", template, allowProjectWrite)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := store.Create(ctx, "other-owner", "other", "Private", json.RawMessage(emptyDocument), allowProjectWrite); err != nil {
		t.Fatal(err)
	}
	literal, err := store.List(ctx, "owner", "%_", 0, 30)
	if err != nil || literal.Total != 1 || len(literal.Items) != 1 || literal.Items[0].ID != plain.ID {
		t.Fatal("literal search or ownership changed", literal, err)
	}
	cards, err := store.List(ctx, "owner", "Template", 0, 30)
	if err != nil || cards.Total != 1 || len(cards.Items) != 1 || cards.Items[0].ID != pinned.ID {
		t.Fatal(cards, err)
	}
	var first struct {
		Elements []map[string]any `json:"elements"`
	}
	if err := json.Unmarshal(cards.Items[0].FirstSlide, &first); err != nil {
		t.Fatal(err)
	}
	if len(first.Elements) < 2 {
		t.Fatal("pinned title/page number missing from card", first)
	}
	empty, err := store.List(ctx, "another-owner", "", 0, 30)
	if err != nil || empty.Total != 0 || len(empty.Items) != 0 {
		t.Fatal("card list crossed accounts", empty, err)
	}
}
