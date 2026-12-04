package document

func validateScene(scene Object) error {
	elements, groups := identities(scene["elements"]), identities(scene["groups"])
	ids := []string{}
	for _, field := range []string{"elements", "groups", "connections", "infographics"} {
		for _, value := range list(scene[field]) {
			ids = append(ids, text(object(value)["id"]))
		}
	}
	if !unique(ids...) {
		return bad("页面内元素、组、连接和信息图 ID 必须唯一")
	}
	for _, value := range list(scene["elements"]) {
		if err := validateElement(object(value)); err != nil {
			return err
		}
	}
	owners := map[string]bool{}
	for id, group := range groups {
		for _, item := range list(group["element_ids"]) {
			element := text(item)
			if elements[element] == nil || owners[element] {
				return bad("分组成员不存在、重复或已属于其他组")
			}
			owners[element] = true
		}
		visited := map[string]bool{id: true}
		parent := text(group["parent_id"])
		for parent != "" {
			if groups[parent] == nil || visited[parent] {
				return bad("分组父级不存在或形成循环")
			}
			visited[parent] = true
			parent = text(groups[parent]["parent_id"])
		}
	}
	for _, value := range list(scene["connections"]) {
		connection := object(value)
		for _, end := range []string{"source", "target"} {
			if has(connection[end+"_id"]) == has(connection[end+"_point"]) {
				return bad("每个连接端点必须且只能指定节点或自由坐标")
			}
			if has(connection[end+"_id"]) {
				element := elements[text(connection[end+"_id"])]
				if element == nil || text(element["kind"]) == "line" {
					return bad("连接节点不存在或不是可连接元素")
				}
			}
		}
		if has(connection["source_id"]) && text(connection["source_id"]) == text(connection["target_id"]) {
			return bad("连接的两个节点必须不同")
		}
	}
	ownedGroups := map[string]bool{}
	for _, value := range list(scene["infographics"]) {
		id := text(object(value)["group_id"])
		if groups[id] == nil || ownedGroups[id] {
			return bad("每个信息图必须拥有现有的独立分组")
		}
		ownedGroups[id] = true
	}
	return nil
}
func validateTemplateScene(scene Object) error {
	if err := validateScene(scene); err != nil {
		return err
	}
	elements := identities(scene["elements"])
	for id := range object(scene["page_types"]) {
		if elements[id] == nil {
			return bad("页型显示规则必须引用场景对象")
		}
	}
	roles, objects := map[string]bool{}, map[string]bool{}
	for _, value := range list(scene["semantics"]) {
		semantic := object(value)
		id, role := text(semantic["element_id"]), text(semantic["role"])
		if roles[role] || objects[id] {
			return bad("每个动态槽位必须关联一个独立对象")
		}
		roles[role] = true
		objects[id] = true
		element := elements[id]
		if element == nil || text(element["kind"]) != "text" {
			return bad("动态槽位必须关联场景中的原生文本对象")
		}
		paragraphs := list(element["paragraphs"])
		if len(paragraphs) == 0 || len(list(object(paragraphs[0])["runs"])) == 0 {
			return bad("动态槽位必须保留文字样式")
		}
	}
	for _, element := range elements {
		if link := object(element["link"]); link != nil && text(link["type"]) == "slide" {
			return bad("模板不能链接尚未创建的文稿页面")
		}
	}
	return nil
}
