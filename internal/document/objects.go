package document

import (
	"math"
	"net/url"
	"slices"
	"strconv"
	"unicode/utf8"
)

func validateParagraph(p Object) error {
	if truth(p["bullet"]) && truth(p["numbered"]) {
		return bad("段落不能同时使用项目符号和编号")
	}
	return nil
}
func validatePaint(p Object) error {
	if p != nil && ((text(p["type"]) == "image") != has(p["asset_id"])) {
		return bad("图片填充必须且只能引用图片素材")
	}
	return nil
}
func validateElement(e Object) error {
	kind := text(e["kind"])
	special := []string{"image", "vector", "formula", "audio", "video", "table", "chart", "line", "path"}
	if kind != "vector" && has(e["vector_color"]) {
		return bad("只有矢量元素可以统一改色")
	}
	if slices.Contains([]string{"image", "vector", "formula", "video", "audio"}, kind) != has(e["asset_id"]) {
		return bad("图片、视频和音频元素必须引用对应素材")
	}
	for field, kinds := range map[string][]string{"table": {"table"}, "chart": {"chart"}, "formula": {"formula"}, "media": {"video", "audio"}, "path": {"path"}} {
		if slices.Contains(kinds, kind) != has(e[field]) {
			return bad("专属内容与元素类型不匹配")
		}
	}
	if slices.Contains(special, kind) && len(list(e["paragraphs"])) > 0 {
		return bad("此类元素不能直接包含段落")
	}
	if kind == "text" && len(list(e["paragraphs"])) == 0 {
		return bad("文本框至少包含一个段落")
	}
	if has(e["image_effects"]) && kind != "image" {
		return bad("图片滤镜只能用于图片元素")
	}
	if has(e["text_layout"]) && slices.Contains(special, kind) {
		return bad("文字布局只能用于文本框和形状")
	}
	crop := object(e["crop"])
	if number(crop["left"])+number(crop["right"]) >= .99 || number(crop["top"])+number(crop["bottom"]) >= .99 {
		return bad("图片裁剪必须保留可见区域")
	}
	for _, p := range list(e["paragraphs"]) {
		if err := validateParagraph(object(p)); err != nil {
			return err
		}
	}
	if err := validatePaint(object(e["paint"])); err != nil {
		return err
	}
	if table := object(e["table"]); table != nil {
		if err := validateTable(table); err != nil {
			return err
		}
	}
	if chart := object(e["chart"]); chart != nil {
		if err := validateChart(chart); err != nil {
			return err
		}
	}
	if link := object(e["link"]); link != nil {
		if text(link["type"]) == "web" {
			uri, err := url.Parse(text(link["target"]))
			if err != nil || (uri.Scheme != "http" && uri.Scheme != "https") || uri.Host == "" {
				return bad("网页链接只支持完整的 HTTP/HTTPS 地址")
			}
		} else if utf8.RuneCountInString(text(link["target"])) > 64 {
			return bad("页面链接目标无效")
		}
	}
	return nil
}
func validateTable(table Object) error {
	rows := list(table["rows"])
	widths := list(table["column_widths"])
	columns := len(widths)
	for _, width := range widths {
		if number(width) <= 0 || number(width) > 10000 {
			return bad("表格列宽必须为正数且不超过 10000")
		}
	}
	covered := map[[2]int]bool{}
	for r, value := range rows {
		row := list(value)
		if len(row) != columns {
			return bad("表格每行必须拥有相同列数")
		}
		for c, value := range row {
			cell := object(value)
			rs, cs := int(number(cell["row_span"])), int(number(cell["col_span"]))
			if covered[[2]int{r, c}] {
				if !truth(cell["covered"]) || rs != 1 || cs != 1 {
					return bad("合并区域内的单元格必须标为覆盖且不能再次合并")
				}
				continue
			}
			if truth(cell["covered"]) || r+rs > len(rows) || c+cs > columns {
				return bad("表格合并区域无效或超出边界")
			}
			for rr := r; rr < r+rs; rr++ {
				for cc := c; cc < c+cs; cc++ {
					if rr == r && cc == c {
						continue
					}
					if covered[[2]int{rr, cc}] {
						return bad("表格合并区域不能交叠")
					}
					covered[[2]int{rr, cc}] = true
				}
			}
		}
	}
	return nil
}
func validateChart(chart Object) error {
	categories := list(chart["categories"])
	for _, series := range list(chart["series"]) {
		if len(list(object(series)["values"])) != len(categories) {
			return bad("图表每个系列的数据数量必须与分类一致")
		}
	}
	for _, category := range categories {
		value := text(category)
		if utf8.RuneCountInString(value) > 200 {
			return bad("图表分类名称不能超过 200 字符")
		}
		if text(chart["type"]) == "scatter" {
			n, err := strconv.ParseFloat(value, 64)
			if err != nil || math.IsNaN(n) || math.IsInf(n, 0) {
				return bad("散点图分类必须为有限的 X 坐标")
			}
		}
	}
	return nil
}
