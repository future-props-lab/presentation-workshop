package document

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"

	"github.com/future-props-lab/fpl-core/packages/go/toolkit/entityedit"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/fault"
	"github.com/future-props-lab/fpl-core/packages/go/toolkit/jsonio"
)

type Operation struct {
	entityedit.Operation
	Entity   string          `json:"entity"`
	Fragment json.RawMessage `json:"fragment"`
}
type Batch struct {
	Expected   int64       `json:"expected_revision"`
	RequestID  string      `json:"request_id"`
	Operations []Operation `json:"operations"`
	canonical  Object
}

func ParseBatch(raw []byte) (Batch, error) {
	var result Batch
	raw, err := contracts.NormalizePython("PresentationOperationsIn", raw)
	if err != nil {
		return result, err
	}
	value, err := decode(raw)
	if err != nil {
		return result, err
	}
	expected := number(value["expected_revision"])
	if expected < 0 || expected >= math.MaxInt64 {
		return result, bad("操作修订版本无效")
	}
	value["expected_revision"] = int64(expected)
	for _, entry := range list(value["operations"]) {
		op := object(entry)
		if op["index"] != nil {
			index := number(op["index"])
			if index >= math.MaxInt || index < 0 {
				return result, bad("操作索引超出范围")
			}
			op["index"] = int(index)
		}
	}
	raw, err = json.Marshal(value)
	if err != nil {
		return result, err
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return result, err
	}
	result.canonical = value
	return result, nil
}
func (b Batch) Fingerprint() (string, error) {
	raw, err := jsonio.PythonJSON(b.canonical)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}
func editCollection(items []any, op entityedit.Operation) ([]any, error) {
	raw, err := json.Marshal(items)
	if err != nil {
		return nil, err
	}
	var values []entityedit.Item
	if err := json.Unmarshal(raw, &values); err != nil {
		return nil, err
	}
	edited, err := entityedit.Edit(values, op)
	if err != nil {
		return nil, err
	}
	raw, err = json.Marshal(edited)
	if err != nil {
		return nil, err
	}
	var result []any
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	err = decoder.Decode(&result)
	return result, err
}
func (d Document) Apply(batch Batch) (Document, error) {
	if batch.canonical == nil {
		return Document{}, bad("需要经校验的操作批次")
	}
	cloned, err := detached(d.Value)
	if err != nil {
		return Document{}, err
	}
	candidate := object(cloned)
	before, err := detached(d.Value)
	if err != nil {
		return Document{}, err
	}
	explicit := map[[2]string]bool{}
	removedSlides := map[string]bool{}
	for _, op := range batch.Operations {
		if op.Entity == "slide" && op.Action == "remove" {
			removedSlides[op.ID] = true
		}
		if op.Entity == "connection" && op.Action == "update" {
			if _, ok := op.Value["waypoints"]; ok && op.ParentID != nil {
				explicit[[2]string{*op.ParentID, op.ID}] = true
			}
		}
		slides := list(candidate["slides"])
		var owner Object
		collection := "slides"
		if op.Entity != "slide" {
			parent := ""
			if op.ParentID != nil {
				parent = *op.ParentID
			}
			owner, err = find(slides, parent)
			if err != nil {
				return Document{}, err
			}
			collection = map[string]string{"element": "elements", "group": "groups", "connection": "connections", "infographic": "infographics"}[op.Entity]
		}
		if op.Entity == "fragment" {
			if err := applyFragment(owner, op); err != nil {
				return Document{}, err
			}
			continue
		}
		if owner == nil {
			owner = candidate
		}
		items := list(owner[collection])
		var removedGroup Object
		if op.Entity == "group" && op.Action == "remove" {
			removedGroup, err = find(items, op.ID)
			if err != nil {
				return Document{}, err
			}
		}
		if op.Entity == "element" && op.Action != "insert" && op.Action != "duplicate" {
			item, err := find(items, op.ID)
			if err != nil {
				return Document{}, err
			}
			unlock := false
			if len(op.Value) == 1 {
				var locked bool
				if value, ok := op.Value["locked"]; ok && json.Unmarshal(value, &locked) == nil && !locked {
					unlock = true
				}
			}
			if truth(item["locked"]) && !(op.Action == "update" && unlock) {
				return Document{}, fault.New(409, "element_locked", "请先解锁元素")
			}
		}
		if op.Entity == "element" && op.Action == "remove" {
			rebaseLayers(owner, map[string]bool{op.ID: true})
		}
		edited, err := editCollection(items, op.Operation)
		if err != nil {
			return Document{}, err
		}
		owner[collection] = edited
		if op.Action == "remove" {
			switch op.Entity {
			case "element":
				prune(owner, map[string]bool{op.ID: true})
			case "group":
				for _, value := range list(owner["groups"]) {
					group := object(value)
					if text(group["parent_id"]) == op.ID {
						group["parent_id"] = removedGroup["parent_id"]
					}
					if text(group["id"]) == text(removedGroup["parent_id"]) {
						group["element_ids"] = append(list(group["element_ids"]), list(removedGroup["element_ids"])...)
					}
				}
				owner["infographics"] = filter(owner["infographics"], func(item Object) bool { return text(item["group_id"]) != op.ID })
			}
		}
		if op.Entity == "slide" && op.Action == "duplicate" {
			id := entityedit.ID(op.Value)
			clone, err := find(edited, id)
			if err != nil {
				return Document{}, err
			}
			mapped, err := remap(clone, id)
			if err != nil {
				return Document{}, err
			}
			for key, value := range mapped {
				clone[key] = value
			}
			for _, value := range list(clone["elements"]) {
				element := object(value)
				if link := object(element["link"]); link != nil && text(link["type"]) == "slide" && text(link["target"]) == op.ID {
					link["target"] = id
				}
			}
		}
	}
	present := identities(candidate["slides"])
	for _, value := range list(candidate["slides"]) {
		for _, entry := range list(object(value)["elements"]) {
			element := object(entry)
			if link := object(element["link"]); link != nil && text(link["type"]) == "slide" {
				target := text(link["target"])
				if removedSlides[target] && present[target] == nil {
					element["link"] = nil
				}
			}
		}
	}
	if err := followBatch(object(before), candidate, explicit); err != nil {
		return Document{}, err
	}
	raw, err := json.Marshal(candidate)
	if err != nil {
		return Document{}, err
	}
	return Normalize(raw)
}
func applyFragment(slide Object, op Operation) error {
	if op.Action == "remove" {
		return removeFragment(slide, op.ID)
	}
	if (op.Action != "insert" && op.Action != "update") || len(op.Fragment) == 0 || string(op.Fragment) == "null" {
		return fault.New(422, "invalid_fragment", "信息图片段需要 insert/update 和 fragment")
	}
	fragment, err := ValidateFragment(op.Fragment)
	if err != nil {
		return err
	}
	if text(fragment["id"]) != op.ID || has(fragment["background_style"]) || has(fragment["transition"]) || text(fragment["section"]) != "" || len(list(fragment["notes_rich"])) > 0 {
		return fault.New(422, "invalid_fragment", "片段 ID 无效或包含页面属性")
	}
	roots := []string{}
	for _, value := range list(fragment["groups"]) {
		g := object(value)
		if g["parent_id"] == nil {
			roots = append(roots, text(g["id"]))
		}
	}
	if len(roots) != 1 || roots[0] != op.ID {
		return fault.New(422, "invalid_fragment", "片段必须有一个与 ID 相同的根组")
	}
	_, members := members(fragment, op.ID)
	if len(members) != len(list(fragment["elements"])) {
		return fault.New(422, "invalid_fragment", "片段元素必须全部属于根组")
	}
	for id := range identities(fragment["elements"]) {
		if !members[id] {
			return fault.New(422, "invalid_fragment", "片段元素必须全部属于根组")
		}
	}
	if op.Action == "update" {
		if err := removeFragment(slide, op.ID); err != nil {
			return err
		}
	}
	for _, value := range list(fragment["connections"]) {
		edge := object(value)
		edge["layer"] = len(list(slide["elements"])) + min(len(list(fragment["elements"])), int(number(edge["layer"])))
	}
	for _, kind := range append(append([]string{}, collections...), "animations", "annotations") {
		slide[kind] = append(list(slide[kind]), list(fragment[kind])...)
	}
	return nil
}
