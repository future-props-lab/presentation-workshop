package document

import (
	"encoding/json"
	"github.com/google/uuid"
	"strings"
)

// RemapImport creates an independent editable scene namespace and clears
// foreign template-library pointers while retaining their complete snapshots.
// Stable aliases make an explicit retry of one import deterministic.
func (d Document) RemapImport(namespace string, assets map[string]string) (Document, error) {
	value, err := detached(d.Value)
	if err != nil {
		return Document{}, err
	}
	var replace func(any) any
	replace = func(value any) any {
		if fields, ok := value.(map[string]any); ok {
			for key, item := range fields {
				switch key {
				case "asset_id", "poster_asset_id", "image_asset_id", "background_asset_id":
					if id := assets[text(item)]; id != "" {
						fields[key] = id
						continue
					}
				}
				fields[key] = replace(item)
			}
			return fields
		}
		if values, ok := value.([]any); ok {
			for i, item := range values {
				values[i] = replace(item)
			}
			return values
		}
		return value
	}
	doc := object(replace(value))
	if binding := object(doc["template"]); binding != nil {
		binding["template_id"] = nil
	}
	pages := map[string]string{}
	for _, value := range list(doc["slides"]) {
		page := object(value)
		id := text(page["id"])
		pages[id] = strings.ReplaceAll(uuid.NewSHA1(uuid.NameSpaceURL, []byte("presentation-import-page\x00"+namespace+"\x00"+id)).String(), "-", "")
	}
	updated := []any{}
	for _, value := range list(doc["slides"]) {
		page := object(value)
		id := pages[text(page["id"])]
		mapped, err := remap(page, id)
		if err != nil {
			return Document{}, err
		}
		mapped["id"] = id
		if layout := object(mapped["layout_source"]); layout != nil {
			layout["template_id"] = nil
		}
		for _, value := range list(mapped["elements"]) {
			element := object(value)
			if link := object(element["link"]); text(link["type"]) == "slide" {
				link["target"] = pages[text(link["target"])]
			}
		}
		updated = append(updated, mapped)
	}
	doc["slides"] = updated
	raw, err := json.Marshal(doc)
	if err != nil {
		return Document{}, err
	}
	return Normalize(raw)
}
