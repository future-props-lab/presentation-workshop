package document

import "slices"

// RenderedAssetIDs excludes hidden objects, editor references and archived
// source images; native packages continue to retain every saved reference.
func (d Document) RenderedAssetIDs() []string {
	ids := map[string]bool{}
	add := func(value any) {
		if id := text(value); id != "" {
			ids[id] = true
		}
	}
	for _, value := range list(d.Value["slides"]) {
		page := object(value)
		add(object(page["background_style"])["asset_id"])
		for _, value := range list(page["elements"]) {
			e := object(value)
			if truth(e["hidden"]) {
				continue
			}
			add(e["asset_id"])
			add(object(e["media"])["poster_asset_id"])
			add(object(e["paint"])["asset_id"])
		}
	}
	result := make([]string, 0, len(ids))
	for id := range ids {
		result = append(result, id)
	}
	slices.Sort(result)
	return result
}
func (d Document) ExportIssues() ([]Object, error) {
	_, diagnostics, err := d.Resolve()
	if err != nil {
		return nil, err
	}
	issues := []Object{}
	issue := func(slide string, element any, code, message string) {
		issues = append(issues, Object{"slide_id": slide, "element_id": element, "code": code, "message": message})
	}
	for _, diagnostic := range diagnostics {
		issue(diagnostic.SlideID, nil, diagnostic.Code, diagnostic.Message)
	}
	for _, value := range list(d.Value["slides"]) {
		page := object(value)
		id := text(page["id"])
		if len(list(page["animations"])) > 0 || page["transition"] != nil {
			issue(id, nil, "static_animation", "工坊动画与翻页效果保留在文稿包中，PPTX 导出静态可编辑对象")
		}
		if len(list(page["annotations"])) > 0 {
			issue(id, nil, "annotations_not_exported", "页面批注与回复保留在文稿包中，不写入 PPTX")
		}
		for _, value := range list(page["elements"]) {
			e := object(value)
			if truth(e["hidden"]) {
				continue
			}
			kind := text(e["kind"])
			if (kind == "table" || kind == "chart") && number(e["opacity"]) != 1 {
				issue(id, e["id"], "object_opacity", "表格与图表的整体透明度不写入 PPTX")
			}
			if e["image_effects"] != nil {
				issue(id, e["id"], "image_effects_baked", "图片滤镜写入 PPTX 的图片像素，原图与可调整滤镜保留在文稿包中")
			}
			chart := object(e["chart"])
			if text(chart["type"]) == "area" && truth(chart["smooth"]) {
				issue(id, e["id"], "area_smoothing", "PPTX 面积图使用直线边界，保留原生数据编辑")
			}
		}
	}
	return issues, nil
}
