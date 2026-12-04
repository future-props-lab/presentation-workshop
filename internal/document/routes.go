package document

import (
	"math"
	"slices"
)

func near(a, b float64) bool { return math.Abs(a-b) < .000001 }
func samePoint(a, b Object) bool {
	return near(number(a["x"]), number(b["x"])) && near(number(a["y"]), number(b["y"]))
}
func point(x, y float64) Object { return Object{"x": x, "y": y} }
func anchor(element Object, side string, offset float64) Object {
	x, y := number(element["x"]), number(element["y"])
	w, h := number(element["width"]), number(element["height"])
	switch side {
	case "left":
	case "right":
		x += w
	default:
		x += w * offset
	}
	switch side {
	case "top":
	case "bottom":
		y += h
	default:
		y += h * offset
	}
	cx, cy := number(element["x"])+w/2, number(element["y"])+h/2
	angle := number(element["rotation"]) * math.Pi / 180
	return point(cx+(x-cx)*math.Cos(angle)-(y-cy)*math.Sin(angle), cy+(x-cx)*math.Sin(angle)+(y-cy)*math.Cos(angle))
}
func checkedWaypoints(points []Object) ([]any, error) {
	result := []Object{}
	for _, p := range points {
		for _, key := range []string{"x", "y"} {
			v := number(p[key])
			if math.IsNaN(v) || math.IsInf(v, 0) || math.Abs(v) > 10000 {
				return nil, bad("走线超出坐标或 32 个路径点限制")
			}
		}
		if len(result) > 0 && samePoint(result[len(result)-1], p) {
			continue
		}
		for len(result) > 1 {
			a, b := result[len(result)-2], result[len(result)-1]
			cross := (number(b["x"])-number(a["x"]))*(number(p["y"])-number(b["y"])) - (number(b["y"])-number(a["y"]))*(number(p["x"])-number(b["x"]))
			dot := (number(b["x"])-number(a["x"]))*(number(p["x"])-number(b["x"])) + (number(b["y"])-number(a["y"]))*(number(p["y"])-number(b["y"]))
			if !near(cross, 0) || dot < 0 {
				break
			}
			result = result[:len(result)-1]
		}
		result = append(result, point(number(p["x"]), number(p["y"])))
	}
	if len(result) < 2 {
		return []any{}, nil
	}
	inner := result[1 : len(result)-1]
	if len(inner) > 32 {
		return nil, bad("走线超出坐标或 32 个路径点限制")
	}
	output := make([]any, len(inner))
	for i, p := range inner {
		output[i] = p
	}
	return output, nil
}
func bridge(next, previous, adjacent Object) []Object {
	if samePoint(next, previous) {
		return nil
	}
	if near(number(previous["x"]), number(adjacent["x"])) {
		return []Object{point(number(next["x"]), number(adjacent["y"]))}
	}
	if near(number(previous["y"]), number(adjacent["y"])) {
		return []Object{point(number(adjacent["x"]), number(next["y"]))}
	}
	return nil
}
func attachEnd(next, previous Object, points []Object, neighbor Object) []Object {
	if len(points) == 0 || samePoint(next, previous) {
		return nil
	}
	adjacent := points[0]
	following := neighbor
	if len(points) > 1 {
		following = points[1]
	}
	if near(number(previous["y"]), number(adjacent["y"])) && near(number(adjacent["x"]), number(following["x"])) {
		adjacent["y"] = next["y"]
		return nil
	}
	if near(number(previous["x"]), number(adjacent["x"])) && near(number(adjacent["y"]), number(following["y"])) {
		adjacent["x"] = next["x"]
		return nil
	}
	return bridge(next, previous, adjacent)
}
func endpoint(elements map[string]Object, edge Object, end string) Object {
	if p := object(edge[end+"_point"]); p != nil {
		return p
	}
	element := elements[text(edge[end+"_id"])]
	if element == nil {
		return nil
	}
	return anchor(element, text(edge[end+"_anchor"]), number(edge[end+"_offset"]))
}
func follows(before, after, edge Object) error {
	points := list(edge["waypoints"])
	old := identities(before["connections"])[text(edge["id"])]
	if len(points) == 0 || old == nil || text(edge["style"]) == "straight" {
		return nil
	}
	previous, current := identities(before["elements"]), identities(after["elements"])
	a, b, c, d := endpoint(previous, edge, "source"), endpoint(previous, edge, "target"), endpoint(current, edge, "source"), endpoint(current, edge, "target")
	if a == nil || b == nil || c == nil || d == nil {
		return nil
	}
	if samePoint(a, c) && samePoint(b, d) {
		return nil
	}
	dx, dy := number(c["x"])-number(a["x"]), number(c["y"])-number(a["y"])
	inner := []Object{}
	for _, p := range points {
		v := object(p)
		inner = append(inner, point(number(v["x"]), number(v["y"])))
	}
	translation := true
	for _, end := range []string{"source", "target"} {
		if !has(edge[end+"_id"]) {
			continue
		}
		id := text(edge[end+"_id"])
		for _, field := range []string{"width", "height", "rotation"} {
			if number(previous[id][field]) != number(current[id][field]) {
				translation = false
			}
		}
	}
	route := []Object{c}
	if translation && near(dx, number(d["x"])-number(b["x"])) && near(dy, number(d["y"])-number(b["y"])) {
		for _, p := range inner {
			route = append(route, point(number(p["x"])+dx, number(p["y"])+dy))
		}
	} else {
		start := attachEnd(c, a, inner, b)
		slices.Reverse(inner)
		end := attachEnd(d, b, inner, c)
		slices.Reverse(inner)
		route = append(route, start...)
		route = append(route, inner...)
		slices.Reverse(end)
		route = append(route, end...)
	}
	route = append(route, d)
	waypoints, err := checkedWaypoints(route)
	if err != nil {
		return err
	}
	edge["waypoints"] = waypoints
	return nil
}
func followBatch(before, after Object, explicit map[[2]string]bool) error {
	oldSlides := identities(before["slides"])
	for _, value := range list(after["slides"]) {
		slide := object(value)
		old := oldSlides[text(slide["id"])]
		if old == nil {
			continue
		}
		edges := identities(old["connections"])
		for _, value := range list(slide["connections"]) {
			edge := object(value)
			if explicit[[2]string{text(slide["id"]), text(edge["id"])}] {
				continue
			}
			previous := edges[text(edge["id"])]
			changed := false
			if previous != nil {
				for _, field := range []string{"source_id", "target_id", "source_anchor", "target_anchor", "style", "source_point", "target_point"} {
					if !semanticEqual(previous[field], edge[field]) {
						changed = true
					}
				}
				for _, field := range []string{"source_offset", "target_offset"} {
					if number(previous[field]) != number(edge[field]) {
						changed = true
					}
				}
			}
			if changed {
				edge["waypoints"] = []any{}
			} else if err := follows(old, slide, edge); err != nil {
				return err
			}
		}
	}
	return nil
}
