package document

import (
	"fmt"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
)

var collections = []string{"elements", "groups", "connections", "infographics"}

func find(items []any, id string) (Object, error) {
	for _, value := range items {
		item := object(value)
		if text(item["id"]) == id {
			return item, nil
		}
	}
	return nil, fault.New(404, "operation_target_not_found", "操作目标不存在")
}
func members(slide Object, root string) (map[string]bool, map[string]bool) {
	groups := map[string]bool{root: true}
	for range list(slide["groups"]) {
		for _, v := range list(slide["groups"]) {
			g := object(v)
			if groups[text(g["parent_id"])] {
				groups[text(g["id"])] = true
			}
		}
	}
	elements := map[string]bool{}
	for _, v := range list(slide["groups"]) {
		g := object(v)
		if groups[text(g["id"])] {
			for _, id := range list(g["element_ids"]) {
				elements[text(id)] = true
			}
		}
	}
	return groups, elements
}
func filter(items any, keep func(Object) bool) []any {
	result := []any{}
	for _, value := range list(items) {
		if keep(object(value)) {
			result = append(result, value)
		}
	}
	return result
}
func prune(slide Object, removed map[string]bool) {
	if layout := object(slide["layout_source"]); layout != nil {
		layout["objects"] = filter(layout["objects"], func(item Object) bool { return !removed[text(item["element_id"])] })
	}
	slide["animations"] = filter(slide["animations"], func(item Object) bool { return !removed[text(item["element_id"])] })
	for _, value := range list(slide["annotations"]) {
		item := object(value)
		if removed[text(item["element_id"])] {
			item["element_id"] = nil
		}
	}
	slide["connections"] = filter(slide["connections"], func(item Object) bool { return !removed[text(item["source_id"])] && !removed[text(item["target_id"])] })
	for _, value := range list(slide["groups"]) {
		g := object(value)
		keep := []any{}
		for _, id := range list(g["element_ids"]) {
			if !removed[text(id)] {
				keep = append(keep, id)
			}
		}
		g["element_ids"] = keep
	}
}
func rebaseLayers(slide Object, removed map[string]bool) {
	for _, value := range list(slide["connections"]) {
		edge := object(value)
		elements := list(slide["elements"])
		end := min(len(elements), int(number(edge["layer"])))
		count := 0
		for _, item := range elements[:max(0, end)] {
			if !removed[text(object(item)["id"])] {
				count++
			}
		}
		edge["layer"] = count
	}
}
func removeFragment(slide Object, id string) error {
	if _, err := find(list(slide["groups"]), id); err != nil {
		return err
	}
	groups, elements := members(slide, id)
	for _, value := range list(slide["elements"]) {
		item := object(value)
		if elements[text(item["id"])] && truth(item["locked"]) {
			return fault.New(409, "element_locked", "请先解锁分组成员")
		}
	}
	rebaseLayers(slide, elements)
	slide["elements"] = filter(slide["elements"], func(o Object) bool { return !elements[text(o["id"])] })
	slide["groups"] = filter(slide["groups"], func(o Object) bool { return !groups[text(o["id"])] })
	slide["infographics"] = filter(slide["infographics"], func(o Object) bool { return !groups[text(o["group_id"])] })
	prune(slide, elements)
	return nil
}
func prefix(value string, count int) string {
	runes := []rune(value)
	return string(runes[:min(len(runes), count)])
}
func remap(slide Object, namespace string) (Object, error) {
	value, err := detached(slide)
	if err != nil {
		return nil, err
	}
	result := object(value)
	mapping := map[string]string{}
	for _, kind := range collections {
		for index, value := range list(result[kind]) {
			mapping[text(object(value)["id"])] = fmt.Sprintf("%s-%c%d", prefix(namespace, 40), kind[0], index)
		}
	}
	for _, kind := range collections {
		for _, value := range list(result[kind]) {
			item := object(value)
			item["id"] = mapping[text(item["id"])]
		}
	}
	for _, value := range list(result["groups"]) {
		g := object(value)
		ids := []any{}
		for _, id := range list(g["element_ids"]) {
			ids = append(ids, mapping[text(id)])
		}
		g["element_ids"] = ids
		parent := mapping[text(g["parent_id"])]
		g["parent_id"] = nil
		if parent != "" {
			g["parent_id"] = parent
		}
	}
	for _, value := range list(result["connections"]) {
		edge := object(value)
		for _, end := range []string{"source", "target"} {
			if has(edge[end+"_id"]) {
				edge[end+"_id"] = mapping[text(edge[end+"_id"])]
			}
		}
	}
	for _, value := range list(result["infographics"]) {
		item := object(value)
		item["group_id"] = mapping[text(item["group_id"])]
	}
	for index, value := range list(result["animations"]) {
		item := object(value)
		item["id"] = fmt.Sprintf("%s-a%d", prefix(namespace, 40), index)
		item["element_id"] = mapping[text(item["element_id"])]
	}
	for index, value := range list(result["annotations"]) {
		item := object(value)
		item["id"] = fmt.Sprintf("%s-n%d", prefix(namespace, 36), index)
		target := mapping[text(item["element_id"])]
		item["element_id"] = nil
		if target != "" {
			item["element_id"] = target
		}
		for replyIndex, value := range list(item["replies"]) {
			object(value)["id"] = fmt.Sprintf("%s-n%dr%d", prefix(namespace, 30), index, replyIndex)
		}
	}
	if layout := object(result["layout_source"]); layout != nil {
		for _, value := range list(layout["objects"]) {
			item := object(value)
			item["element_id"] = mapping[text(item["element_id"])]
		}
	}
	return result, nil
}
