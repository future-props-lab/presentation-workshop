"""Generate independent synthetic oracle cases from the archived provider model."""
from copy import deepcopy
import json
from pathlib import Path

from pydantic import ValidationError
from fpl_presentation.business.schemas.document import PresentationDocument


def main():
    base = {"version": 3, "width": 1280, "height": 720, "slides": [{"id": "slide-1", "background": "#FFFFFF", "notes": "", "elements": []}]}
    rect = {"id": "element-1", "kind": "rect", "x": 10, "y": 20, "width": 100, "height": 80, "rotation": 0, "locked": False, "fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 1, "paragraphs": [], "asset_id": None, "crop": {"left": 0, "right": 0, "top": 0, "bottom": 0}}
    text_element = {**deepcopy(rect), "kind": "text", "paragraphs": [{"runs": [{"text": "Synthetic", "font": "Arial", "size": 20, "color": "#000000", "bold": False, "italic": False, "underline": False}], "align": "left", "line_height": 1.2, "bullet": False}]}
    cases = []

    def add(name, change=lambda doc: None):
        value = deepcopy(base)
        change(value)
        case = {"name": name, "input": value}
        try:
            result = PresentationDocument.model_validate(value)
            case.update(valid=True, expected=result.model_dump(mode="json"), source_version=result.source_version)
        except ValidationError:
            case["valid"] = False
        cases.append(case)

    add("empty editable slide")
    add("legacy version one", lambda d: d.update(version=1))
    add("legacy version two", lambda d: d.update(version=2))
    add("native rectangle defaults", lambda d: d["slides"][0]["elements"].append(deepcopy(rect)))
    add("native rich text defaults", lambda d: d["slides"][0]["elements"].append(deepcopy(text_element)))
    add("unknown field", lambda d: d.update(unexpected="synthetic"))
    add("duplicate slide identity", lambda d: d["slides"].append(deepcopy(d["slides"][0])))
    add("v4 semantics require v4", lambda d: d["slides"][0].update(title="semantic title"))
    add("unknown chapter", lambda d: (d.update(version=4), d["slides"][0].update(chapter_id="missing")))
    add("duplicate chapters", lambda d: d.update(version=4, chapters=[{"id": "c", "title": "A"}, {"id": "c", "title": "B"}]))
    add("notes rich mismatch", lambda d: d["slides"][0].update(notes="different", notes_rich=deepcopy(text_element["paragraphs"])))
    add("missing animation object", lambda d: d["slides"][0].update(animations=[{"id": "a", "element_id": "missing"}]))
    add("missing annotation object", lambda d: d["slides"][0].update(annotations=[{"id": "a", "text": "comment", "element_id": "missing"}]))
    add("group missing element", lambda d: d["slides"][0].update(groups=[{"id": "group", "element_ids": ["missing"]}]))
    add("group cycle", lambda d: d["slides"][0].update(groups=[{"id": "group", "parent_id": "group"}]))
    add("connection endpoint missing", lambda d: d["slides"][0].update(connections=[{"id": "link"}]))
    add("free connection", lambda d: d["slides"][0].update(connections=[{"id": "link", "source_point": {"x": 0, "y": 0}, "target_point": {"x": 100, "y": 100}}]))
    add("missing infographic group", lambda d: d["slides"][0].update(infographics=[{"id": "i", "group_id": "missing", "format": "scene", "source": "synthetic"}]))
    add("image requires original", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "kind": "image"}))
    add("crop removes all image", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "crop": {"left": .6, "right": .4, "top": 0, "bottom": 0}}))
    add("paint requires image", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "paint": {"type": "image"}}))
    add("image paint accepts original", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "paint": {"type": "image", "asset_id": "image-original"}}))
    add("web link rejects executable URL", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "link": {"type": "web", "target": "javascript:alert(1)"}}))
    add("missing slide hyperlink", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "link": {"type": "slide", "target": "missing"}}))
    add("native table", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "kind": "table", "table": {"rows": [[{"text": "cell"}]], "column_widths": [100]}}))
    add("table span out of bounds", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "kind": "table", "table": {"rows": [[{"row_span": 2}]], "column_widths": [100]}}))
    add("chart series mismatch", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "kind": "chart", "chart": {"type": "line", "categories": ["a", "b"], "series": [{"name": "series", "values": [1]}]}}))
    add("scatter rejects nonfinite x", lambda d: d["slides"][0]["elements"].append({**deepcopy(rect), "kind": "chart", "chart": {"type": "scatter", "categories": ["NaN"], "series": [{"name": "series", "values": [1]}]}}))
    add("pinned v1 template", lambda d: d.update(version=4, template={"name": "Synthetic template", "snapshot": {}}))
    add("pinned template size mismatch", lambda d: d.update(version=4, width=1920, template={"name": "Synthetic template", "snapshot": {}}))
    add("v5 native template scene", lambda d: d.update(version=5, template={"name": "Synthetic native template", "snapshot": {"version": 2, "global_scene": {"elements": [{**deepcopy(rect), "id": "template-element"}]}}}))
    add("v1 template rejects native scene", lambda d: d.update(version=5, template={"name": "Synthetic native template", "snapshot": {"version": 1, "global_scene": {"elements": [deepcopy(rect)]}}}))
    add("template reserved fixed ID", lambda d: d.update(version=4, template={"name": "Synthetic", "snapshot": {"fixed": [{"id": "title"}]}}))
    add("unbound override image validation", lambda d: d.update(version=4, template_overrides={"fixed": [{"id": "fixed-image", "kind": "image"}]}))
    destination = Path(__file__).resolve().parents[1] / "internal/document/testdata/python-documents.json"
    destination.parent.mkdir(parents=True, exist_ok=True)
    destination.write_text(json.dumps(cases, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps({"cases": len(cases), "valid": sum(c["valid"] for c in cases)}))


if __name__ == "__main__":
    main()
