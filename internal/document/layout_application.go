package document

import (
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"slices"
)

func bindingChanged() error {
	return fault.New(409, "template_binding_changed", "模板绑定已变化，请重新选择模板")
}

func applyLayouts(doc, target Object, mappings []any, textStyle bool) ([]Object, error) {
	issues := []Object{}
	definition := object(target["definition"])
	if number(definition["version"]) < 2 || len(mappings) == 0 {
		return nil, bad("请选择 v2 模板、目标页面及明确的对象映射")
	}
	seen := map[string]bool{}
	pages := identities(doc["slides"])
	for _, value := range mappings {
		mapping := object(value)
		id := text(mapping["slide_id"])
		if seen[id] {
			return nil, bad("目标页面不能重复")
		}
		seen[id] = true
		page := pages[id]
		if page == nil {
			return nil, bad("指定页面不存在")
		}
		source := identities(page["elements"])
		defaults := identities(object(object(object(definition["layouts"])[text(mapping["page_type"])])["defaults"])["elements"])
		links := Object{"template_id": target["id"], "template_revision": target["revision"], "page_type": mapping["page_type"], "objects": mapping["objects"]}
		raw, err := normalizedDefinition("PresentationLayoutSource", links)
		if err != nil {
			return nil, err
		}
		links = raw
		mapped, used := map[string]bool{}, map[string]bool{}
		for _, value := range list(links["objects"]) {
			link := object(value)
			e, prototype := source[text(link["element_id"])], defaults[text(link["default_id"])]
			if e == nil || prototype == nil {
				return nil, bad("版式映射引用了不存在的正文或默认对象")
			}
			if mapped[text(link["element_id"])] || used[text(link["default_id"])] {
				return nil, bad("版式对象映射必须一一对应")
			}
			mapped[text(link["element_id"])], used[text(link["default_id"])] = true, true
			if text(e["kind"]) != text(prototype["kind"]) {
				return nil, bad("映射对象类型不同，请明确选择同类型对象")
			}
			before := geometry(e)
			for _, key := range []string{"x", "y", "width", "height", "rotation", "flip_x", "flip_y"} {
				e[key] = prototype[key]
			}
			if textStyle && len(list(e["paragraphs"])) > 0 && len(list(prototype["paragraphs"])) > 0 {
				style := object(list(prototype["paragraphs"])[0])
				if runs := list(style["runs"]); len(runs) > 0 {
					run := object(runs[0])
					for _, value := range list(e["paragraphs"]) {
						paragraph := object(value)
						paragraph["align"], paragraph["line_height"] = style["align"], style["line_height"]
						for _, value := range list(paragraph["runs"]) {
							actual := object(value)
							for _, key := range []string{"font", "size", "color", "bold", "italic", "underline"} {
								actual[key] = run[key]
							}
						}
					}
				}
			}
			after := geometry(e)
			if !semanticEqual(before, after) {
				name := text(e["name"])
				if name == "" {
					name = text(e["id"])
				}
				issues = append(issues, Object{"slide_id": id, "code": "object_moved", "element_id": e["id"], "message": "移动对象：" + name, "before": before, "after": after})
			}
		}
		page["layout_source"], page["page_type"] = links, mapping["page_type"]
		unmatched, unused := []string{}, []string{}
		for id := range source {
			if !mapped[id] {
				unmatched = append(unmatched, id)
			}
		}
		for id := range defaults {
			if !used[id] {
				unused = append(unused, id)
			}
		}
		slices.Sort(unmatched)
		slices.Sort(unused)
		if len(unmatched) > 0 || len(unused) > 0 {
			issues = append(issues, Object{"slide_id": id, "code": "unmatched_content", "message": "未映射正文保持原样；未匹配默认内容不会插入", "element_ids": unmatched, "default_ids": unused})
		}
		for _, value := range list(page["elements"]) {
			e := object(value)
			eid := text(e["id"])
			if mapped[eid] && (number(e["x"]) < 0 || number(e["y"]) < 0 || number(e["x"])+number(e["width"]) > number(doc["width"]) || number(e["y"])+number(e["height"]) > number(doc["height"])) {
				issues = append(issues, Object{"slide_id": id, "code": "layout_overflow", "element_id": eid, "message": "对象超出页面"})
			}
			if !mapped[eid] || truth(e["hidden"]) {
				continue
			}
			for _, otherValue := range list(page["elements"]) {
				other := object(otherValue)
				oid := text(other["id"])
				if eid == oid || truth(other["hidden"]) || (mapped[oid] && oid < eid) {
					continue
				}
				if min(number(e["x"])+number(e["width"]), number(other["x"])+number(other["width"])) > max(number(e["x"]), number(other["x"])) && min(number(e["y"])+number(e["height"]), number(other["y"])+number(other["height"])) > max(number(e["y"]), number(other["y"])) {
					issues = append(issues, Object{"slide_id": id, "code": "layout_overlap", "element_ids": []string{eid, oid}, "message": "对象边界重叠，请检查是否为预期叠放"})
				}
			}
		}
	}
	doc["version"] = 5
	return issues, nil
}
func geometry(e Object) []any { return []any{e["x"], e["y"], e["width"], e["height"], e["rotation"]} }
