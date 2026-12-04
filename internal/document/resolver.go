package document

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

type Diagnostic struct {
	SlideID    string `json:"slide_id"`
	Code       string `json:"code"`
	Message    string `json:"message"`
	NextOffset *int   `json:"next_offset,omitempty"`
}
type chapterEntry struct {
	id, title string
	page      int
}

func chapterEntries(doc Object, definition Object) []chapterEntry {
	names := identities(doc["chapters"])
	seen := map[string]bool{}
	entries := []chapterEntry{}
	for index, value := range list(doc["slides"]) {
		slide := object(value)
		id := text(slide["chapter_id"])
		if id != "" && !seen[id] {
			seen[id] = true
			entries = append(entries, chapterEntry{id, text(names[id]["title"]), int(number(definition["number_start"])) + index})
		}
	}
	return entries
}
func resolvedStyle(style, definition, snapshot Object) Object {
	result := Object{}
	for key, value := range style {
		result[key] = value
	}
	if text(style["font"]) == text(snapshot["font"]) {
		result["font"] = definition["font"]
	}
	if text(style["color"]) == text(snapshot["foreground"]) {
		result["color"] = definition["foreground"]
	} else if text(style["color"]) == text(snapshot["accent"]) {
		result["color"] = definition["accent"]
	}
	return result
}
func renderElement(id, kind string, box Object, content string, style Object, asset any, fill string, opacity any) (Object, error) {
	paragraphs := []any{}
	if kind == "text" {
		paragraphs = append(paragraphs, Object{"runs": []any{Object{"text": content, "font": style["font"], "size": style["size"], "color": style["color"], "bold": style["bold"], "italic": false, "underline": false}}, "align": style["align"], "line_height": 1.2, "bullet": false})
	}
	fillOpacity := 0
	if kind == "rect" {
		fillOpacity = 1
	}
	parts := strings.Split(id, "-")
	value := Object{"id": id, "name": "模板 · " + parts[len(parts)-1], "kind": kind, "x": box["x"], "y": box["y"], "width": box["width"], "height": box["height"], "rotation": 0, "locked": true, "fill": fill, "fill_opacity": fillOpacity, "stroke": fill, "stroke_width": 0, "opacity": opacity, "paragraphs": paragraphs, "asset_id": asset, "crop": Object{"left": 0, "right": 0, "top": 0, "bottom": 0}}
	return normalizedDefinition("PresentationElement", value)
}
func sceneIDs(scene Object, prefix string) map[string]string {
	roles := map[string]string{}
	for _, value := range list(scene["semantics"]) {
		s := object(value)
		roles[text(s["element_id"])] = text(s["role"])
	}
	result := map[string]string{}
	index := 0
	for _, kind := range collections {
		for _, value := range list(scene[kind]) {
			id := text(object(value)["id"])
			role := roles[id]
			if role == "" {
				role = "object"
			}
			result[id] = prefix + role + "-" + strconv.Itoa(index)
			index++
		}
	}
	return result
}
func remappedID(ids map[string]string, value any) any {
	if result := ids[text(value)]; result != "" {
		return result
	}
	return nil
}
func instantiate(scene Object, prefix string, texts map[string]string, hidden []string, definition, snapshot Object, pageType string) (Object, error) {
	cloned, err := detached(scene)
	if err != nil {
		return nil, err
	}
	result := object(cloned)
	ids := sceneIDs(scene, prefix)
	roles := map[string]string{}
	for _, value := range list(scene["semantics"]) {
		s := object(value)
		roles[text(s["element_id"])] = text(s["role"])
	}
	for _, value := range list(result["elements"]) {
		element := object(value)
		original := text(element["id"])
		role := roles[original]
		element["id"] = ids[original]
		element["locked"] = texts != nil
		element["hidden"] = truth(element["hidden"]) || slices.Contains(hidden, original) || slices.Contains(hidden, role)
		if allowed, ok := object(scene["page_types"])[original]; pageType != "" && ok {
			found := false
			for _, v := range list(allowed) {
				found = found || text(v) == pageType
			}
			if !found {
				element["hidden"] = true
			}
		}
		if role != "" && texts != nil {
			content := texts[role]
			element["hidden"] = truth(element["hidden"]) || content == ""
			paragraphs := list(element["paragraphs"])
			prototype := object(paragraphs[0])
			runs := list(prototype["runs"])
			run := object(runs[0])
			run["text"] = content
			prototype["runs"] = []any{run}
			element["paragraphs"] = []any{prototype}
		}
		if definition != nil && snapshot != nil {
			for _, value := range list(element["paragraphs"]) {
				for _, value := range list(object(value)["runs"]) {
					run := object(value)
					if text(run["font"]) == text(snapshot["font"]) {
						run["font"] = definition["font"]
					}
					if text(run["color"]) == text(snapshot["foreground"]) {
						run["color"] = definition["foreground"]
					} else if text(run["color"]) == text(snapshot["accent"]) {
						run["color"] = definition["accent"]
					}
				}
			}
		}
	}
	for _, value := range list(result["groups"]) {
		g := object(value)
		g["id"] = ids[text(g["id"])]
		g["parent_id"] = remappedID(ids, g["parent_id"])
		members := []any{}
		for _, value := range list(g["element_ids"]) {
			members = append(members, ids[text(value)])
		}
		g["element_ids"] = members
	}
	for _, value := range list(result["connections"]) {
		edge := object(value)
		edge["id"] = ids[text(edge["id"])]
		edge["source_id"] = remappedID(ids, edge["source_id"])
		edge["target_id"] = remappedID(ids, edge["target_id"])
	}
	for _, value := range list(result["infographics"]) {
		item := object(value)
		item["id"] = ids[text(item["id"])]
		item["group_id"] = ids[text(item["group_id"])]
	}
	return result, nil
}
func continuation(doc Object, offset int) bool {
	return anySlide(doc, func(slide Object) bool {
		return text(slide["page_type"]) == "toc" && int(number(slide["toc_offset"])) == offset
	})
}
func tocOverflow(doc, slide, layout Object, entries []chapterEntry) *Diagnostic {
	offset, capacity := int(number(slide["toc_offset"])), int(number(layout["toc_capacity"]))
	if len(entries) > offset+capacity && !continuation(doc, offset+capacity) {
		next := offset + capacity
		return &Diagnostic{SlideID: text(slide["id"]), Code: "toc_overflow", Message: "目录未完全展示，请添加目录续页", NextOffset: &next}
	}
	return nil
}
func numberLabel(doc, definition Object, index int) string {
	label := strconv.Itoa(int(number(definition["number_start"])) + index)
	if truth(definition["number_total"]) {
		label += " / " + strconv.Itoa(len(list(doc["slides"])))
	}
	return label
}
func hiddenNumber(definition Object, pageType string) bool {
	for _, value := range list(definition["number_hidden_types"]) {
		if text(value) == pageType {
			return true
		}
	}
	return false
}
func nativePage(doc, slide Object, index int, definition Object, entries []chapterEntry) (Object, error) {
	pageType := text(slide["page_type"])
	layout := object(object(definition["layouts"])[pageType])
	names := identities(doc["chapters"])
	numberText := numberLabel(doc, definition, index)
	if hiddenNumber(definition, pageType) {
		numberText = ""
	}
	toc := []string{}
	start, capacity := int(number(slide["toc_offset"])), int(number(layout["toc_capacity"]))
	if pageType == "toc" {
		for _, entry := range entries[min(len(entries), start):min(len(entries), start+capacity)] {
			toc = append(toc, entry.title+"    "+strconv.Itoa(entry.page))
		}
	}
	texts := map[string]string{"chapter": text(names[text(slide["chapter_id"])]["title"]), "title": text(slide["title"]), "number": numberText, "toc": strings.Join(toc, "\n")}
	hidden := []string{}
	for _, value := range list(slide["template_hidden"]) {
		hidden = append(hidden, text(value))
	}
	binding := object(doc["template"])
	global, err := instantiate(object(definition["global_scene"]), fmt.Sprintf("master-%d-global-", index), texts, hidden, definition, object(binding["snapshot"]), pageType)
	if err != nil {
		return nil, err
	}
	page, err := instantiate(object(layout["scene"]), fmt.Sprintf("master-%d-page-", index), texts, hidden, definition, object(binding["snapshot"]), pageType)
	if err != nil {
		return nil, err
	}
	offset := len(list(global["elements"])) + len(list(page["elements"]))
	for _, value := range list(slide["connections"]) {
		edge := object(value)
		edge["layer"] = int(number(edge["layer"])) + offset
	}
	for _, value := range list(page["connections"]) {
		edge := object(value)
		edge["layer"] = int(number(edge["layer"])) + len(list(global["elements"]))
	}
	for _, kind := range collections {
		combined := append(append([]any{}, list(global[kind])...), list(page[kind])...)
		slide[kind] = append(combined, list(slide[kind])...)
	}
	slide["background"] = layout["background"]
	slide["background_style"] = nil
	return slide, nil
}

// Resolve expands a detached render view. Saved body and pinned template remain unchanged.
func (d Document) Resolve() (Document, []Diagnostic, error) {
	value, err := detached(d.Value)
	if err != nil {
		return Document{}, nil, err
	}
	doc := object(value)
	issues := []Diagnostic{}
	binding := object(doc["template"])
	if binding == nil {
		return Document{Value: doc, SourceVersion: d.SourceVersion}, issues, nil
	}
	definition, err := effectiveTemplate(binding, object(doc["template_overrides"]))
	if err != nil {
		return Document{}, nil, err
	}
	entries := chapterEntries(doc, definition)
	chapters := identities(doc["chapters"])
	for index, value := range list(doc["slides"]) {
		slide := object(value)
		source, _ := detached(slide)
		original := object(source)
		layout := object(object(definition["layouts"])[text(slide["page_type"])])
		if number(definition["version"]) == 2 {
			if _, err := nativePage(doc, slide, index, definition, entries); err != nil {
				return Document{}, nil, err
			}
			titles := []Object{}
			for _, value := range list(slide["elements"]) {
				e := object(value)
				if strings.HasPrefix(text(e["id"]), fmt.Sprintf("master-%d-page-title-", index)) && !truth(e["hidden"]) {
					titles = append(titles, e)
				}
			}
			overlap := false
			for _, value := range list(original["elements"]) {
				e := object(value)
				if truth(e["hidden"]) {
					continue
				}
				for _, title := range titles {
					if number(e["x"]) < number(title["x"])+number(title["width"]) && number(e["x"])+number(e["width"]) > number(title["x"]) && number(e["y"]) < number(title["y"])+number(title["height"]) && number(e["y"])+number(e["height"]) > number(title["y"]) {
						overlap = true
					}
				}
			}
			if overlap {
				issues = append(issues, Diagnostic{SlideID: text(slide["id"]), Code: "body_overlap", Message: "正文与模板标题区域可能重叠；正文位置未自动调整"})
			}
			tocVisible := false
			for _, value := range list(slide["elements"]) {
				e := object(value)
				tocVisible = tocVisible || (strings.HasPrefix(text(e["id"]), fmt.Sprintf("master-%d-page-toc-", index)) && !truth(e["hidden"]))
			}
			if text(slide["page_type"]) == "toc" && tocVisible {
				if issue := tocOverflow(doc, slide, layout, entries); issue != nil {
					issues = append(issues, *issue)
				}
			}
			continue
		}
		hidden := map[string]bool{}
		for _, value := range list(slide["template_hidden"]) {
			hidden[text(value)] = true
		}
		prefix := fmt.Sprintf("master-%d", index)
		behind, front := []any{}, []any{}
		slide["background"] = layout["background"]
		slide["background_style"] = nil
		textSlot := func(role, content string, slot Object) error {
			if content != "" && truth(slot["visible"]) && !hidden[role] {
				e, err := renderElement(prefix+"-"+role, "text", slot, content, resolvedStyle(object(slot["style"]), definition, object(binding["snapshot"])), nil, "#FFFFFF", 1)
				if err != nil {
					return err
				}
				front = append(front, e)
			}
			return nil
		}
		if has(layout["background_asset_id"]) && !hidden["background"] {
			e, err := renderElement(prefix+"-background", "image", Object{"x": 0, "y": 0, "width": doc["width"], "height": doc["height"]}, "", nil, layout["background_asset_id"], "#FFFFFF", 1)
			if err != nil {
				return Document{}, nil, err
			}
			behind = append(behind, e)
		}
		if err := textSlot("chapter", text(chapters[text(slide["chapter_id"])]["title"]), object(layout["chapter"])); err != nil {
			return Document{}, nil, err
		}
		if err := textSlot("title", text(slide["title"]), object(layout["title"])); err != nil {
			return Document{}, nil, err
		}
		if !hiddenNumber(definition, text(slide["page_type"])) {
			if err := textSlot("number", numberLabel(doc, definition, index), object(layout["number"])); err != nil {
				return Document{}, nil, err
			}
		}
		toc := object(layout["toc"])
		if text(slide["page_type"]) == "toc" && !hidden["toc"] && truth(toc["visible"]) {
			if issue := tocOverflow(doc, slide, layout, entries); issue != nil {
				issues = append(issues, *issue)
			}
			start, capacity := int(number(slide["toc_offset"])), int(number(layout["toc_capacity"]))
			for row, entry := range entries[min(start, len(entries)):min(start+capacity, len(entries))] {
				box := Object{}
				for key, value := range toc {
					box[key] = value
				}
				box["y"] = number(toc["y"]) + float64(row)*number(toc["height"])/float64(capacity)
				box["height"] = number(toc["height"]) / float64(capacity)
				if err := textSlot("toc-"+strconv.Itoa(row), entry.title+"    "+strconv.Itoa(entry.page), box); err != nil {
					return Document{}, nil, err
				}
			}
		}
		for fixedIndex, value := range list(definition["fixed"]) {
			item := object(value)
			visible := false
			for _, page := range list(item["page_types"]) {
				visible = visible || text(page) == text(slide["page_type"])
			}
			if visible && !hidden[text(item["id"])] {
				e, err := renderElement(prefix+"-fixed-"+strconv.Itoa(fixedIndex), text(item["kind"]), item, text(item["text"]), resolvedStyle(object(item["style"]), definition, object(binding["snapshot"])), item["asset_id"], text(item["fill"]), item["opacity"])
				if err != nil {
					return Document{}, nil, err
				}
				if text(item["layer"]) == "behind" {
					behind = append(behind, e)
				} else {
					front = append(front, e)
				}
			}
		}
		overlap := false
		for _, value := range list(original["elements"]) {
			e := object(value)
			overlap = overlap || (!truth(e["hidden"]) && number(e["y"]) < number(layout["body_top"]) && number(e["y"])+number(e["height"]) > number(object(layout["title"])["y"]))
		}
		if overlap {
			issues = append(issues, Diagnostic{SlideID: text(slide["id"]), Code: "body_overlap", Message: "正文与模板标题区域可能重叠；正文位置未自动调整"})
		}
		for _, value := range list(slide["connections"]) {
			edge := object(value)
			edge["layer"] = int(number(edge["layer"])) + len(behind)
		}
		slide["elements"] = append(append(behind, list(slide["elements"])...), front...)
	}
	doc["template"] = nil
	return Document{Value: doc, SourceVersion: d.SourceVersion}, issues, nil
}
func (d Document) Materialize() (Document, error) {
	expanded, _, err := d.Resolve()
	if err != nil {
		return Document{}, err
	}
	for _, value := range list(expanded.Value["slides"]) {
		slide := object(value)
		ids := map[string]string{}
		for _, kind := range collections {
			for _, value := range list(slide[kind]) {
				id := text(object(value)["id"])
				if strings.HasPrefix(id, "master-") {
					ids[id] = "native-" + id
				}
			}
		}
		for _, value := range list(slide["elements"]) {
			e := object(value)
			if id := ids[text(e["id"])]; id != "" {
				e["id"] = id
				e["locked"] = false
			}
		}
		replace := func(v any) any {
			if id := ids[text(v)]; id != "" {
				return id
			}
			return v
		}
		for _, value := range list(slide["groups"]) {
			g := object(value)
			g["id"] = replace(g["id"])
			g["parent_id"] = replace(g["parent_id"])
			members := []any{}
			for _, value := range list(g["element_ids"]) {
				members = append(members, replace(value))
			}
			g["element_ids"] = members
		}
		for _, value := range list(slide["connections"]) {
			e := object(value)
			e["id"] = replace(e["id"])
			e["source_id"] = replace(e["source_id"])
			e["target_id"] = replace(e["target_id"])
		}
		for _, value := range list(slide["infographics"]) {
			e := object(value)
			e["id"] = replace(e["id"])
			e["group_id"] = replace(e["group_id"])
		}
		slide["layout_source"] = nil
	}
	expanded.Value["template"] = nil
	overrides, err := normalizedDefinition("TemplateOverrides", Object{})
	if err != nil {
		return Document{}, err
	}
	expanded.Value["template_overrides"] = overrides
	raw, err := expanded.JSON()
	if err != nil {
		return Document{}, err
	}
	return Normalize(raw)
}
