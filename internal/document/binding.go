package document

import (
	"encoding/json"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
	"slices"
)

// ParseTemplateChange validates the provider's explicit mapping contract. No
// content inference or automatic removal of body objects is performed.
func ParseTemplateChange(raw []byte, applying bool) (Object, error) {
	name := "TemplateChangeIn"
	if applying {
		name = "TemplateChangeApply"
	}
	normalized, err := contracts.NormalizePython(name, raw)
	if err != nil {
		return nil, err
	}
	value, err := decode(normalized)
	if err != nil {
		return nil, err
	}
	for _, key := range []string{"expected_revision", "template_revision"} {
		if value[key] == nil {
			continue
		}
		raw, err := json.Marshal(value[key])
		if err != nil {
			return nil, err
		}
		var revision jsonio.Integer64
		if err := json.Unmarshal(raw, &revision); err != nil || revision < 0 {
			return nil, bad("需要有效的修订版本")
		}
		value[key] = int64(revision)
	}
	return value, nil
}

type TemplateChange struct {
	Document Document
	Changes  []string
	Affected []string
	Issues   []Object
}

// ChangeTemplate operates on a detached document and a revision-pinned target.
// The persistence owner must still check both revisions in its write transaction.
func (d Document) ChangeTemplate(request, target Object) (TemplateChange, error) {
	result := TemplateChange{Changes: []string{}, Affected: []string{}, Issues: []Object{}}
	value, err := detached(d.Value)
	if err != nil {
		return result, err
	}
	candidate := Document{Value: object(value), SourceVersion: d.SourceVersion}
	doc := candidate.Value
	action := text(request["action"])
	if action == "unbind" {
		if object(doc["template"]) == nil {
			return result, bad("当前文稿尚未绑定模板")
		}
		candidate, err = candidate.Materialize()
		if err != nil {
			return result, err
		}
		result.Changes = []string{"解除绑定；当前模板内容转为普通可编辑对象"}
	} else {
		if target == nil {
			return result, bad("请选择模板及对应版本")
		}
		definition := object(target["definition"])
		binding := object(doc["template"])
		if (action == "update" || action == "layout") && (binding == nil || text(binding["template_id"]) != text(target["id"])) {
			return result, bindingChanged()
		}
		if !semanticEqual(definition["width"], doc["width"]) || !semanticEqual(definition["height"], doc["height"]) {
			return result, bad("模板尺寸不同；更换模板不会调整正文，请使用相同尺寸的模板")
		}
		previous := object(binding["snapshot"])
		labels := map[string]string{"layouts": "五种页型布局、标题和背景", "fixed": "固定元素", "font": "全局字体", "foreground": "文字颜色", "accent": "强调色", "number_start": "页码起始值", "number_total": "总页数显示", "number_hidden_types": "页码适用页型"}
		for _, key := range []string{"version", "global_scene", "width", "height", "font", "foreground", "accent", "number_start", "number_total", "number_hidden_types", "layouts", "fixed"} {
			if !semanticEqual(previous[key], definition[key]) {
				label := labels[key]
				if label == "" {
					label = key
				}
				result.Changes = append(result.Changes, label)
			}
		}
		if action == "layout" {
			if len(list(request["mappings"])) > 0 || request["chapters"] != nil {
				return result, bad("正文套版不能同时修改章节或转换标题")
			}
			result.Issues, err = applyLayouts(doc, target, list(request["layout_mappings"]), truth(request["apply_text_style"]))
			if err != nil {
				return result, err
			}
			detail := "保留文字样式、正文、素材、裁剪和备注"
			if truth(request["apply_text_style"]) {
				detail = "同步文字样式"
			}
			result.Changes = []string{"仅应用指定页面的明确版式映射", detail}
		} else if len(list(request["layout_mappings"])) > 0 {
			return result, bad("正文版式必须单独预览应用，不能混入绑定变更")
		}
		if binding == nil && len(list(request["mappings"])) != len(list(doc["slides"])) {
			return result, bad("首次绑定必须逐页确认标题对象与章节；不能自动猜测正文")
		}
		mappings := identities(request["mappings"])
		// Page mappings use slide_id, rather than scene entity IDs.
		mappings = map[string]Object{}
		pages := identities(doc["slides"])
		for _, value := range list(request["mappings"]) {
			mapping := object(value)
			id := text(mapping["slide_id"])
			if mappings[id] != nil || pages[id] == nil {
				return result, bad("页面映射重复或引用了不存在的页面")
			}
			mappings[id] = mapping
		}
		if request["chapters"] != nil {
			doc["chapters"] = request["chapters"]
		}
		for _, value := range list(doc["slides"]) {
			page := object(value)
			mapping := mappings[text(page["id"])]
			if mapping == nil {
				continue
			}
			remove := map[string]bool{}
			elements := identities(page["elements"])
			for _, value := range list(mapping["title_element_ids"]) {
				id := text(value)
				element := elements[id]
				if element == nil {
					return result, bad("标题对象不存在，请重新确认")
				}
				if text(element["kind"]) != "text" {
					return result, bad("只能将明确选择的文字对象转换为模板标题")
				}
				remove[id] = true
			}
			for _, value := range list(page["groups"]) {
				for _, id := range list(object(value)["element_ids"]) {
					if remove[text(id)] {
						return result, bad("请先取消标题对象的分组后转换")
					}
				}
			}
			for _, value := range list(page["connections"]) {
				edge := object(value)
				if remove[text(edge["source_id"])] || remove[text(edge["target_id"])] {
					return result, bad("标题对象仍有关联连线，请先解除关联")
				}
			}
			for _, kind := range []string{"animations", "annotations"} {
				for _, value := range list(page[kind]) {
					if remove[text(object(value)["element_id"])] {
						return result, bad("标题对象仍有动画或批注，请先解除关联")
					}
				}
			}
			kept := []any{}
			for _, value := range list(page["elements"]) {
				if !remove[text(object(value)["id"])] {
					kept = append(kept, value)
				}
			}
			page["elements"] = kept
			for _, key := range []string{"title", "chapter_id", "page_type"} {
				page[key] = mapping[key]
			}
		}
		if action != "layout" {
			if err := preserveLegacyOverrides(doc, definition); err != nil {
				return result, err
			}
			version := 4
			if number(definition["version"]) == 2 {
				version = 5
			}
			doc["version"] = max(int(number(doc["version"])), version)
			doc["template"] = Object{"template_id": target["id"], "template_revision": target["revision"], "name": target["title"], "snapshot": definition}
		}
		raw, err := json.Marshal(doc)
		if err != nil {
			return result, err
		}
		candidate, err = Normalize(raw)
		if err != nil {
			return result, err
		}
	}
	after, diagnostics, err := candidate.Resolve()
	if err != nil {
		return result, err
	}
	for _, diagnostic := range diagnostics {
		raw, _ := json.Marshal(diagnostic)
		issue, err := decode(raw)
		if err != nil {
			return result, err
		}
		result.Issues = append(result.Issues, issue)
	}
	// Resolve diagnostics precede layout diagnostics, as in the existing API.
	if len(diagnostics) > 0 {
		n := len(result.Issues) - len(diagnostics)
		result.Issues = append(append([]Object{}, result.Issues[n:]...), result.Issues[:n]...)
	}
	before, _, err := d.Resolve()
	if err != nil {
		return result, err
	}
	oldPages := identities(before.Value["slides"])
	for _, value := range list(after.Value["slides"]) {
		page := object(value)
		id := text(page["id"])
		if !semanticEqual(page, oldPages[id]) {
			result.Affected = append(result.Affected, id)
		}
	}
	result.Document = candidate
	return result, nil
}

func preserveLegacyOverrides(doc, target Object) error {
	binding := object(doc["template"])
	if binding == nil || number(object(binding["snapshot"])["version"]) != 1 || number(target["version"]) != 2 {
		return nil
	}
	overrides := object(doc["template_overrides"])
	effective, err := effectiveTemplate(binding, overrides)
	if err != nil {
		return err
	}
	for pageType := range object(overrides["layouts"]) {
		cloned, err := detached(object(effective["layouts"])[pageType])
		if err != nil {
			return err
		}
		layout := object(cloned)
		scene := Object{"elements": []any{}, "semantics": []any{}}
		for _, role := range []string{"chapter", "title", "number", "toc"} {
			slot := object(layout[role])
			element, err := renderElement("slot-"+role, "text", slot, role, object(slot["style"]), nil, "#FFFFFF", 1)
			if err != nil {
				return err
			}
			element["hidden"], element["locked"] = !truth(slot["visible"]), false
			scene["elements"] = append(list(scene["elements"]), element)
			scene["semantics"] = append(list(scene["semantics"]), Object{"element_id": element["id"], "role": role})
		}
		if layout["background_asset_id"] != nil {
			element, err := renderElement("legacy-background", "image", Object{"x": 0, "y": 0, "width": doc["width"], "height": doc["height"]}, "", nil, layout["background_asset_id"], "#FFFFFF", 1)
			if err != nil {
				return err
			}
			scene["elements"] = append([]any{element}, list(scene["elements"])...)
		}
		layout["scene"], layout["defaults"] = scene, object(object(target["layouts"])[pageType])["defaults"]
		object(overrides["layouts"])[pageType] = layout
	}
	if overrides["fixed"] != nil {
		cloned, err := detached(target["global_scene"])
		if err != nil {
			return err
		}
		scene := object(cloned)
		for _, value := range list(overrides["fixed"]) {
			item := object(value)
			element, err := renderElement(text(item["id"]), text(item["kind"]), item, text(item["text"]), object(item["style"]), item["asset_id"], text(item["fill"]), item["opacity"])
			if err != nil {
				return err
			}
			element["locked"] = false
			elements := slices.DeleteFunc(list(scene["elements"]), func(v any) bool { return text(object(v)["id"]) == text(element["id"]) })
			scene["elements"] = append(elements, element)
			object(scene["page_types"])[text(element["id"])] = item["page_types"]
		}
		overrides["global_scene"] = scene
	}
	return nil
}
