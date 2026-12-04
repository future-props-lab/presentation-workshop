package document

import "slices"

import "encoding/json"

var pageTypes = []string{"cover", "toc", "section", "content", "ending"}

func NormalizeTemplate(raw []byte) (Object, error) {
	normalized, err := contracts.Normalize("TemplateDefinition", raw)
	if err != nil {
		return nil, err
	}
	definition, err := decode(normalized)
	if err != nil {
		return nil, err
	}
	if err := validateTemplate(definition); err != nil {
		return nil, err
	}
	return definition, nil
}
func TemplateDocument(definition Object, name string) (Document, error) {
	version := 4
	if number(definition["version"]) == 2 {
		version = 5
	}
	raw, err := json.Marshal(Object{"version": version, "width": definition["width"], "height": definition["height"], "template": Object{"name": name, "snapshot": definition}, "slides": []any{Object{"id": "template-preview", "background": "#FFFFFF", "notes": "", "elements": []any{}}}})
	if err != nil {
		return Document{}, err
	}
	return Normalize(raw)
}
func DefaultPage(definition Object, pageType, id string, templateID *string, revision int64) (Object, error) {
	if !slices.Contains(pageTypes, pageType) {
		return nil, bad("页型无效")
	}
	layout := object(object(definition["layouts"])[pageType])
	scene := object(layout["defaults"])
	fragment, err := instantiate(scene, id+"-", nil, nil, nil, nil, "")
	if err != nil {
		return nil, err
	}
	ids := sceneIDs(scene, id+"-")
	links := []any{}
	for _, value := range list(scene["elements"]) {
		identity := text(object(value)["id"])
		links = append(links, Object{"element_id": ids[identity], "default_id": identity})
	}
	page := Object{"id": id, "background": layout["background"], "notes": "", "page_type": pageType, "layout_source": Object{"template_id": templateID, "template_revision": revision, "page_type": pageType, "objects": links}}
	for _, kind := range collections {
		page[kind] = fragment[kind]
	}
	raw, err := json.Marshal(page)
	if err != nil {
		return nil, err
	}
	return NormalizeSlide(raw)
}

func nonemptyOverrides(overrides Object) bool {
	for key, value := range overrides {
		if key == "layouts" {
			if len(object(value)) > 0 {
				return true
			}
		} else if value != nil {
			return true
		}
	}
	return false
}
func emptyScene(scene Object) bool {
	return len(object(scene["page_types"])) == 0 && len(list(scene["elements"])) == 0 && len(list(scene["groups"])) == 0 && len(list(scene["connections"])) == 0 && len(list(scene["infographics"])) == 0 && len(list(scene["semantics"])) == 0
}
func validateFixed(item Object) error {
	if (text(item["kind"]) == "image") != has(item["asset_id"]) {
		return bad("固定图片必须选择托管素材，文字和形状不能引用图片")
	}
	return nil
}
func validateOverrides(overrides Object) error {
	if scene := object(overrides["global_scene"]); scene != nil {
		if err := validateTemplateScene(scene); err != nil {
			return err
		}
	}
	for _, value := range object(overrides["layouts"]) {
		layout := object(value)
		for _, key := range []string{"scene", "defaults"} {
			if err := validateTemplateScene(object(layout[key])); err != nil {
				return err
			}
		}
	}
	for _, value := range list(overrides["fixed"]) {
		if err := validateFixed(object(value)); err != nil {
			return err
		}
	}
	return nil
}
func effectiveTemplate(binding, overrides Object) (Object, error) {
	value, err := detached(binding["snapshot"])
	if err != nil {
		return nil, err
	}
	definition := object(value)
	for key, value := range overrides {
		if value == nil {
			continue
		}
		if key == "layouts" {
			layouts := object(definition["layouts"])
			for page, layout := range object(value) {
				layouts[page] = layout
			}
		} else {
			definition[key] = value
		}
	}
	definition, err = normalizedDefinition("TemplateDefinition", definition)
	if err != nil {
		return nil, err
	}
	if err := validateTemplate(definition); err != nil {
		return nil, err
	}
	return definition, nil
}
func validateTemplate(definition Object) error {
	global := object(definition["global_scene"])
	if err := validateTemplateScene(global); err != nil {
		return err
	}
	if len(list(global["semantics"])) > 0 {
		return bad("动态槽位只属于页型固定层")
	}
	layouts := object(definition["layouts"])
	if len(layouts) != 5 {
		return bad("模板必须包含五种页型")
	}
	for _, page := range pageTypes {
		if layouts[page] == nil {
			return bad("模板必须包含五种页型")
		}
	}
	if number(definition["version"]) == 1 && !emptyScene(global) {
		return bad("原生模板场景需要 v2 模板")
	}
	fixedIDs := []string{}
	for _, value := range list(definition["fixed"]) {
		item := object(value)
		id := text(item["id"])
		if slices.Contains([]string{"chapter", "title", "number", "toc", "background"}, id) {
			return bad("固定元素不能使用保留槽位名称")
		}
		fixedIDs = append(fixedIDs, id)
		if err := validateFixed(item); err != nil {
			return err
		}
		if number(item["x"])+number(item["width"]) > number(definition["width"]) || number(item["y"])+number(item["height"]) > number(definition["height"]) {
			return bad("固定元素不能超出页面")
		}
	}
	if !unique(fixedIDs...) {
		return bad("固定元素 ID 必须唯一")
	}
	globalElements := identities(global["elements"])
	for _, value := range layouts {
		layout := object(value)
		scene, defaults := object(layout["scene"]), object(layout["defaults"])
		for _, item := range []Object{scene, defaults} {
			if err := validateTemplateScene(item); err != nil {
				return err
			}
			if number(definition["version"]) == 1 && !emptyScene(item) {
				return bad("原生模板场景需要 v2 模板")
			}
		}
		if len(list(defaults["semantics"])) > 0 {
			return bad("动态槽位只属于页型固定层")
		}
		for id := range identities(scene["elements"]) {
			if globalElements[id] != nil {
				return bad("全局固定层与页型固定层不能使用相同对象 ID")
			}
		}
		if len(list(global["elements"]))+len(list(scene["elements"])) > 100 {
			return bad("全局固定层和页型固定层合计最多 100 个对象")
		}
		for _, key := range []string{"chapter", "title", "number", "toc"} {
			slot := object(layout[key])
			if number(slot["x"])+number(slot["width"]) > number(definition["width"]) || number(slot["y"])+number(slot["height"]) > number(definition["height"]) {
				return bad("模板槽位不能超出页面")
			}
		}
	}
	return nil
}
