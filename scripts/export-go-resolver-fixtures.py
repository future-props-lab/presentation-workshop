"""Synthetic render-view oracle; no files, exports, databases or model calls."""
from copy import deepcopy
import json
from pathlib import Path

from fpl_presentation.business.schemas.document import PresentationDocument
from fpl_presentation.business.templates.resolver import resolve_document, materialize


def main():
    rect = {"id": "body", "kind": "rect", "x": 64, "y": 100, "width": 100, "height": 80, "rotation": 0, "locked": False, "fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 1, "paragraphs": [], "asset_id": None, "crop": {"left": 0, "right": 0, "top": 0, "bottom": 0}}
    title = {**deepcopy(rect), "id": "title-prototype", "kind": "text", "y": 88, "width": 800, "height": 64, "paragraphs": [{"runs": [{"text": "prototype", "font": "Microsoft YaHei", "size": 32, "color": "#142B45", "bold": True, "italic": False, "underline": False}], "align": "left", "line_height": 1.2, "bullet": False}]}
    base = {"version": 4, "width": 1280, "height": 720, "template": {"name": "Synthetic", "snapshot": {}}, "slides": [{"id": "slide", "background": "#FFFFFF", "notes": "", "title": "Native title", "elements": []}]}
    cases = []

    def add(name, change=lambda d: None):
        value = deepcopy(base)
        change(value)
        snapshot = value["template"]["snapshot"]
        if "layouts" in snapshot:
            for page_type in ("cover", "toc", "section", "content", "ending"):
                snapshot["layouts"].setdefault(page_type, {})
        doc = PresentationDocument.model_validate(value)
        resolved, issues = resolve_document(doc)
        detached = materialize(doc)
        cases.append({"name": name, "input": value, "resolved": resolved.model_dump(mode="json"), "issues": issues, "materialized": detached.model_dump(mode="json")})

    add("legacy pinned title and page number")
    add("legacy hidden title", lambda d: d["slides"][0].update(template_hidden=["title"]))
    add("legacy shape overlap diagnostic", lambda d: d["slides"][0]["elements"].append(deepcopy(rect)))
    add("legacy fixed layers and background image", lambda d: d["template"]["snapshot"].update(layouts={"content": {"background_asset_id": "background-original"}}, fixed=[{"id": "decoration", "kind": "rect", "layer": "behind"}, {"id": "logo", "kind": "image", "asset_id": "logo-original", "layer": "front"}]))
    add("legacy style overrides", lambda d: d.update(template_overrides={"font": "Arial", "foreground": "#AA3300", "number_total": True, "number_start": 5}))

    def toc(d):
        d["chapters"] = [{"id": f"chapter-{i}", "title": f"Chapter {i}"} for i in range(9)]
        d["slides"] = [{"id": "toc", "page_type": "toc", "background": "#FFFFFF", "notes": "", "elements": []}] + [{"id": f"slide-{i}", "chapter_id": f"chapter-{i}", "title": f"Title {i}", "background": "#FFFFFF", "notes": "", "elements": []} for i in range(9)]

    add("legacy toc overflow", toc)
    add("legacy toc continuation", lambda d: (toc(d), d["slides"].append({"id": "toc-next", "page_type": "toc", "toc_offset": 7, "background": "#FFFFFF", "notes": "", "elements": []})))

    def native(d):
        d["version"] = 5
        d["template"]["snapshot"] = {"version": 2, "global_scene": {"elements": [{**deepcopy(rect), "id": "global-shape"}]}, "layouts": {"content": {"scene": {"elements": [deepcopy(title)], "semantics": [{"element_id": "title-prototype", "role": "title"}]}}}}

    add("native semantic title and global scene", native)
    add("native title hidden retains object", lambda d: (native(d), d["slides"][0].update(template_hidden=["title"])))
    add("native body overlap diagnostic", lambda d: (native(d), d["slides"][0]["elements"].append(deepcopy(rect))))
    add("native scene style overrides", lambda d: (native(d), d.update(template_overrides={"font": "Consolas", "foreground": "#AA3300"})))

    def native_connections(d):
        native(d)
        scene = d["template"]["snapshot"]["global_scene"]
        scene["elements"].append({**deepcopy(rect), "id": "global-target", "x": 400})
        scene["groups"] = [{"id": "global-group", "element_ids": ["global-shape", "global-target"]}]
        scene["connections"] = [{"id": "global-edge", "source_id": "global-shape", "target_id": "global-target", "layer": 1}]

    add("native scene connector and group remapping", native_connections)
    add("native page-filtered element", lambda d: (native(d), d["template"]["snapshot"]["layouts"]["content"]["scene"].update(page_types={"title-prototype": ["cover"]})))
    destination = Path(__file__).resolve().parents[1] / "internal/document/testdata/python-resolver.json"
    destination.write_text(json.dumps(cases, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps({"cases": len(cases)}))


if __name__ == "__main__":
    main()
