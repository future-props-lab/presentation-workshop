// Package document owns native presentation structure and semantic validation in Go.
package document

import (
	"bytes"
	_ "embed"
	"encoding/json"
	"fmt"
	"reflect"
	"strings"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/contract"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
)

//go:embed schema.json
var schema []byte
var contracts = func() *contract.Bundle {
	bundle, err := contract.New(schema)
	if err != nil {
		panic(err)
	}
	return bundle
}()

type Object = map[string]any
type Document struct {
	Value         Object
	SourceVersion int
}

func bad(message string) error { return fault.New(422, "invalid_document", message) }
func object(v any) Object      { value, _ := v.(map[string]any); return value }
func list(v any) []any         { value, _ := v.([]any); return value }
func text(v any) string        { value, _ := v.(string); return value }
func number(v any) float64 {
	switch value := v.(type) {
	case json.Number:
		n, _ := value.Float64()
		return n
	case float64:
		return value
	case int:
		return float64(value)
	case int64:
		return float64(value)
	}
	return 0
}
func semanticEqual(a, b any) bool {
	numeric := func(v any) bool {
		switch v.(type) {
		case json.Number, float64, int, int64:
			return true
		}
		return false
	}
	if numeric(a) && numeric(b) {
		return number(a) == number(b)
	}
	if left, ok := a.(map[string]any); ok {
		right, ok := b.(map[string]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for key, value := range left {
			other, exists := right[key]
			if !exists || !semanticEqual(value, other) {
				return false
			}
		}
		return true
	}
	if left, ok := a.([]any); ok {
		right, ok := b.([]any)
		if !ok || len(left) != len(right) {
			return false
		}
		for i := range left {
			if !semanticEqual(left[i], right[i]) {
				return false
			}
		}
		return true
	}
	return reflect.DeepEqual(a, b)
}
func truth(v any) bool { value, _ := v.(bool); return value }
func has(v any) bool   { return v != nil }
func decode(raw []byte) (Object, error) {
	var value Object
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	err := decoder.Decode(&value)
	return value, err
}
func detached(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	var result any
	err = decoder.Decode(&result)
	return result, err
}
func Normalize(raw []byte) (Document, error) {
	var result Document
	if len(raw) > 64<<20 {
		return result, bad("文稿结构不能超过 8 MiB")
	}
	value, err := decode(raw)
	if err != nil {
		return result, bad("文稿结构无效")
	}
	source := int(number(value["version"]))
	if source == 1 || source == 2 {
		value["version"] = json.Number("3")
	}
	raw, err = json.Marshal(value)
	if err != nil {
		return result, err
	}
	normalized, err := contracts.Normalize("PresentationDocument", raw)
	if err != nil {
		return result, err
	}
	value, err = decode(normalized)
	if err != nil {
		return result, err
	}
	if err := validateDocument(value); err != nil {
		return result, err
	}
	canonical, err := jsonio.PythonJSONCompact(value)
	if err != nil {
		return result, err
	}
	if len(canonical) > 8<<20 {
		return result, bad("文稿结构不能超过 8 MiB")
	}
	return Document{Value: value, SourceVersion: source}, nil
}
func (d Document) JSON() (json.RawMessage, error) { return jsonio.Bytes(d.Value) }
func unique(ids ...string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return false
		}
		seen[id] = true
	}
	return true
}
func identities(items any) map[string]Object {
	result := map[string]Object{}
	for _, v := range list(items) {
		o := object(v)
		result[text(o["id"])] = o
	}
	return result
}
func validateDocument(doc Object) error {
	slides := list(doc["slides"])
	version := int(number(doc["version"]))
	chapters := identities(doc["chapters"])
	if len(chapters) != len(list(doc["chapters"])) {
		return bad("章节 ID 必须唯一")
	}
	binding := object(doc["template"])
	overrides := object(doc["template_overrides"])
	if err := validateOverrides(overrides); err != nil {
		return err
	}
	if binding != nil {
		if err := validateTemplate(object(binding["snapshot"])); err != nil {
			return err
		}
		effective, err := effectiveTemplate(binding, overrides)
		if err != nil {
			return err
		}
		if number(effective["width"]) != number(doc["width"]) || number(effective["height"]) != number(doc["height"]) {
			return bad("模板尺寸必须与文稿一致")
		}
	}
	needsV4 := binding != nil || len(chapters) > 0 || nonemptyOverrides(overrides)
	needsV5 := (binding != nil && number(object(binding["snapshot"])["version"]) >= 2) || has(overrides["global_scene"])
	allIDs := []string{}
	slideIDs := identities(doc["slides"])
	for _, value := range slides {
		slide := object(value)
		if err := validateSlide(slide); err != nil {
			return err
		}
		allIDs = append(allIDs, text(slide["id"]))
		if title := text(slide["title"]); title != "" || has(slide["chapter_id"]) || text(slide["page_type"]) != "content" || len(list(slide["template_hidden"])) > 0 || number(slide["toc_offset"]) != 0 {
			needsV4 = true
		}
		needsV5 = needsV5 || has(slide["layout_source"])
		if has(slide["chapter_id"]) && chapters[text(slide["chapter_id"])] == nil {
			return bad("页面引用的章节不存在")
		}
		if len(list(slide["elements"])) > 200 && (version < 4 || binding != nil) {
			return bad("正文每页最多 200 个元素；解绑后的模板外观最多可保留 300 个元素")
		}
		for _, field := range []string{"elements", "groups", "connections", "infographics", "animations", "annotations"} {
			for _, value := range list(slide[field]) {
				item := object(value)
				allIDs = append(allIDs, text(item["id"]))
				if field == "annotations" {
					for _, reply := range list(item["replies"]) {
						allIDs = append(allIDs, text(object(reply)["id"]))
					}
				}
			}
		}
		for _, connection := range list(slide["connections"]) {
			if (version < 4 || binding != nil) && number(object(connection)["layer"]) > 200 {
				return bad("正文连接层级不能超过 200")
			}
		}
		for _, value := range list(slide["elements"]) {
			element := object(value)
			if binding != nil && strings.HasPrefix(text(element["id"]), "master-") {
				return bad("master- 为模板解析层保留的元素前缀")
			}
			if link := object(element["link"]); link != nil && text(link["type"]) == "slide" && slideIDs[text(link["target"])] == nil {
				return bad("页面超链接指向不存在的页面")
			}
		}
	}
	if !unique(allIDs...) {
		return bad("页面和元素 ID 必须唯一")
	}
	if version < 5 && needsV5 {
		return bad("原生模板布局需要 v5 文稿")
	}
	if version < 4 && needsV4 {
		return bad("模板和页面语义需要 v4 文稿")
	}
	return nil
}
func validateSlide(slide Object) error {
	if err := validateScene(slide); err != nil {
		return err
	}
	elements := identities(slide["elements"])
	if rich := slide["notes_rich"]; rich != nil {
		paragraphs := []string{}
		for _, v := range list(rich) {
			p := object(v)
			if err := validateParagraph(p); err != nil {
				return err
			}
			var line strings.Builder
			for _, run := range list(p["runs"]) {
				line.WriteString(text(object(run)["text"]))
			}
			paragraphs = append(paragraphs, line.String())
		}
		if text(slide["notes"]) != strings.Join(paragraphs, "\n") {
			return bad("富文本备注的纯文本与内容必须一致")
		}
	}
	if layout := object(slide["layout_source"]); layout != nil {
		mapped, defaults := []string{}, []string{}
		for _, v := range list(layout["objects"]) {
			o := object(v)
			id := text(o["element_id"])
			if elements[id] == nil {
				return bad("版式映射必须引用本页现有对象")
			}
			mapped = append(mapped, id)
			defaults = append(defaults, text(o["default_id"]))
		}
		if !unique(mapped...) || !unique(defaults...) {
			return bad("版式对象映射必须一一对应")
		}
	}
	for _, field := range []string{"annotations", "animations"} {
		for _, v := range list(slide[field]) {
			item := object(v)
			if has(item["element_id"]) && elements[text(item["element_id"])] == nil {
				return bad("批注和动画必须引用当前页面的元素")
			}
		}
	}
	return validatePaint(object(slide["background_style"]))
}

func normalizedDefinition(name string, value Object) (Object, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return nil, err
	}
	raw, err = contracts.Normalize(name, raw)
	if err != nil {
		return nil, err
	}
	return decode(raw)
}
func NormalizeSlide(raw []byte) (Object, error) {
	normalized, err := contracts.Normalize("PresentationSlide", raw)
	if err != nil {
		return nil, err
	}
	slide, err := decode(normalized)
	if err != nil {
		return nil, err
	}
	if err := validateSlide(slide); err != nil {
		return nil, err
	}
	return slide, nil
}

// NormalizeTransport validates a named provider-owned input; it does not run a business mutation.
func NormalizeTransport(name string, raw []byte) (json.RawMessage, error) {
	return contracts.Normalize(name, raw)
}
func ValidateFragment(raw []byte) (Object, error) {
	normalized, err := contracts.Normalize("PresentationFragment", raw)
	if err != nil {
		return nil, err
	}
	fragment, err := decode(normalized)
	if err != nil {
		return nil, err
	}
	if has(fragment["reference"]) || has(fragment["image_asset_id"]) {
		return nil, bad("片段不能携带页面参考图或归档图")
	}
	if err := validateSlide(fragment); err != nil {
		return nil, err
	}
	return fragment, nil
}
func (d Document) String() string {
	return fmt.Sprintf("PresentationDocument(v%d, %d slides)", int(number(d.Value["version"])), len(list(d.Value["slides"])))
}
