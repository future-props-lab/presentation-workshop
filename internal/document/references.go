package document

import "slices"

import "github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"

// References includes saved body, archived images and both the pinned/effective template.
// Inactive unbound overrides have no published resource ownership of their own.
func (d Document) References() (map[string][]string, error) {
	references := map[string]map[string]bool{}
	add := func(value any, kind string) {
		id := text(value)
		if id == "" {
			return
		}
		if references[id] == nil {
			references[id] = map[string]bool{}
		}
		references[id][kind] = true
	}
	elements := func(values any) {
		for _, value := range list(values) {
			element := object(value)
			kind := text(element["kind"])
			if kind != "audio" && kind != "video" {
				kind = "image"
			}
			add(element["asset_id"], kind)
			add(object(element["media"])["poster_asset_id"], "image")
			add(object(element["paint"])["asset_id"], "image")
		}
	}
	if binding := object(d.Value["template"]); binding != nil {
		effective, err := effectiveTemplate(binding, object(d.Value["template_overrides"]))
		if err != nil {
			return nil, err
		}
		for _, definition := range []Object{object(binding["snapshot"]), effective} {
			elements(object(definition["global_scene"])["elements"])
			for _, value := range object(definition["layouts"]) {
				layout := object(value)
				add(layout["background_asset_id"], "image")
				elements(object(layout["scene"])["elements"])
				elements(object(layout["defaults"])["elements"])
			}
			for _, value := range list(definition["fixed"]) {
				add(object(value)["asset_id"], "image")
			}
		}
	}
	for _, value := range list(d.Value["slides"]) {
		slide := object(value)
		add(object(slide["reference"])["asset_id"], "image")
		add(slide["image_asset_id"], "image")
		add(object(slide["background_style"])["asset_id"], "image")
		elements(slide["elements"])
	}
	result := map[string][]string{}
	for id, kinds := range references {
		for kind := range kinds {
			result[id] = append(result[id], kind)
		}
		slices.Sort(result[id])
	}
	return result, nil
}
func (d Document) AssetIDs() ([]string, error) {
	references, err := d.References()
	if err != nil {
		return nil, err
	}
	result := make([]string, 0, len(references))
	for id := range references {
		result = append(result, id)
	}
	slices.Sort(result)
	return result, nil
}
func (d Document) NeedsV4() bool {
	return object(d.Value["template"]) != nil || len(list(d.Value["chapters"])) > 0 || nonemptyOverrides(object(d.Value["template_overrides"])) || anySlide(d.Value, func(slide Object) bool {
		return text(slide["title"]) != "" || has(slide["chapter_id"]) || text(slide["page_type"]) != "content" || len(list(slide["template_hidden"])) > 0 || number(slide["toc_offset"]) != 0
	})
}
func anySlide(doc Object, predicate func(Object) bool) bool {
	for _, value := range list(doc["slides"]) {
		if predicate(object(value)) {
			return true
		}
	}
	return false
}
func (d Document) NeedsV3() bool {
	if number(d.Value["width"]) != 1280 || number(d.Value["height"]) != 720 {
		return true
	}
	return anySlide(d.Value, func(slide Object) bool {
		if len(list(slide["animations"])) > 0 || has(slide["transition"]) || has(slide["background_style"]) || text(slide["section"]) != "" || has(slide["notes_rich"]) || len(list(slide["annotations"])) > 0 {
			return true
		}
		for _, value := range list(slide["elements"]) {
			element := object(value)
			for _, field := range []string{"paint", "shadow", "text_layout", "image_effects", "path", "link"} {
				if has(element[field]) {
					return true
				}
			}
			if text(element["name"]) != "" || truth(element["hidden"]) || slices.Contains([]string{"table", "chart", "formula", "video", "audio"}, text(element["kind"])) {
				return true
			}
			for _, value := range list(element["paragraphs"]) {
				p := object(value)
				for _, field := range []string{"indent", "first_line_indent", "space_before", "space_after"} {
					if number(p[field]) != 0 {
						return true
					}
				}
				for _, value := range list(p["runs"]) {
					run := object(value)
					if truth(run["strike"]) || has(run["highlight"]) || text(run["script"]) != "normal" || truth(run["code"]) {
						return true
					}
				}
			}
		}
		return false
	})
}
func (d Document) CheckReplacement(candidate Document) error {
	if candidate.SourceVersion < 5 && number(d.Value["version"]) >= 5 {
		return fault.New(422, "document_downgrade", "当前文稿包含原生模板布局，请更新客户端后保存")
	}
	if candidate.SourceVersion < 4 && d.NeedsV4() {
		return fault.New(422, "document_downgrade", "当前文稿包含模板数据，请更新客户端后保存")
	}
	if candidate.SourceVersion < 3 && d.NeedsV3() {
		return fault.New(422, "document_downgrade", "当前文稿包含新版内容，请更新客户端后保存")
	}
	return nil
}
