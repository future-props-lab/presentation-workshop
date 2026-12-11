"""Synthetic oracle for the provider's pure scene transformation, never persistence."""
import ast
from copy import deepcopy
from datetime import datetime, timezone
import hashlib
import json
import math
from pathlib import Path
from types import SimpleNamespace

from fpl_presentation.business.schemas.document import PresentationDocument, PresentationProjectPut
from fpl_presentation.business.schemas.operations import PresentationOperationsIn
from fpl_presentation.runtime.operation_errors import OperationError

ROOT = Path(__file__).resolve().parents[1]


def pure_functions(relative, names, namespace):
    source = ROOT / "maintenance/reference-python/python/fpl_presentation" / relative
    selected = [node for node in ast.parse(source.read_text()).body if isinstance(node, ast.FunctionDef) and node.name in names]
    if len(selected) != len(names):
        raise ValueError("pure function set changed; review the oracle export")
    exec(compile(ast.Module(body=selected, type_ignores=[]), str(source), "exec"), namespace)


def main():
    scope = {"deepcopy": deepcopy, "math": math, "OperationError": OperationError, "PresentationProjectPut": PresentationProjectPut, "COLLECTIONS": ("elements", "groups", "connections", "infographics")}
    pure_functions("runtime/entity_edits.py", {"find", "edit"}, scope)
    pure_functions("business/scene_edits.py", {"group_members", "prune", "remove_fragment", "rebase_layers_after_removal", "remap", "apply_fragment"}, scope)
    pure_functions("business/connection_routes.py", {"near", "same", "anchor", "checked_waypoints", "bridge", "attach_end", "follow_connection", "follow_batch"}, scope)
    pure_functions("business/operations.py", {"transform"}, scope)
    rect = {"id": "element-1", "kind": "rect", "x": 10, "y": 20, "width": 100, "height": 80, "rotation": 0, "locked": False, "fill": "#FFFFFF", "stroke": "#000000", "stroke_width": 1, "paragraphs": [], "asset_id": None, "crop": {"left": 0, "right": 0, "top": 0, "bottom": 0}}
    slide = {"id": "slide-1", "background": "#FFFFFF", "notes": "", "elements": [rect, {**deepcopy(rect), "id": "element-2", "x": 300, "y": 200}], "groups": [{"id": "group-1", "element_ids": ["element-1"]}], "connections": [{"id": "edge-1", "source_id": "element-1", "target_id": "element-2", "waypoints": [{"x": 200, "y": 60}, {"x": 200, "y": 240}], "layer": 1}], "animations": [{"id": "animation-1", "element_id": "element-1"}], "annotations": [{"id": "annotation-1", "element_id": "element-1", "text": "synthetic", "replies": [{"id": "reply-1", "text": "reply"}]}]}
    base = {"version": 3, "width": 1280, "height": 720, "slides": [slide]}
    cases = []

    def op(entity, action, identity, value=None, **kw):
        return {"entity": entity, "action": action, "id": identity, "value": value or {}, **({"parent_id": "slide-1"} if entity != "slide" else {}), **kw}

    def add(name, operations, change=lambda d: None):
        doc = deepcopy(base)
        change(doc)
        current = SimpleNamespace(title="Synthetic", document=PresentationDocument.model_validate(doc))
        body = PresentationOperationsIn.model_validate({"request_id": "operation-once", "expected_revision": 0, "operations": operations})
        normalized = body.model_dump(mode="json")
        fingerprint = hashlib.sha256(json.dumps(normalized, ensure_ascii=False, sort_keys=True).encode()).hexdigest()
        case = {"name": name, "document": current.document.model_dump(mode="json"), "batch": {"request_id": "operation-once", "expected_revision": 0, "operations": operations}, "normalized_batch": normalized, "fingerprint": fingerprint}
        try:
            result = scope["transform"](current, body)
            case.update(valid=True, expected=result.document.model_dump(mode="json"))
        except (ValueError, OperationError) as error:
            case.update(valid=False, code=getattr(error, "code", "validation_error"))
        cases.append(case)

    add("move one end follows path", [op("element", "update", "element-1", {"y": 70})])
    add("translate both ends", [op("element", "update", "element-1", {"x": 30, "y": 40}), op("element", "update", "element-2", {"x": 320, "y": 220})])
    add("changed anchor clears path", [op("connection", "update", "edge-1", {"source_anchor": "top"})])
    add("explicit path kept", [op("element", "update", "element-1", {"y": 70}), op("connection", "update", "edge-1", {"waypoints": [{"x": 250, "y": 110}, {"x": 250, "y": 240}]})])
    add("element removal prunes all references", [op("element", "remove", "element-1")])
    add("locked element cannot move", [op("element", "update", "element-1", {"x": 200})], lambda d: d["slides"][0]["elements"][0].update(locked=True))
    add("explicit unlock before edit", [op("element", "update", "element-1", {"locked": False}), op("element", "update", "element-1", {"x": 200})], lambda d: d["slides"][0]["elements"][0].update(locked=True))
    add("duplicate slide remaps children", [op("slide", "duplicate", "slide-1", {"id": "slide-copy"})])
    add("duplicate slide self link", [op("slide", "duplicate", "slide-1", {"id": "slide-copy"})], lambda d: d["slides"][0]["elements"][0].update(link={"type": "slide", "target": "slide-1"}))
    add("duplicate slide nested groups", [op("slide", "duplicate", "slide-1", {"id": "slide-copy"})], lambda d: d["slides"][0]["groups"].extend([{"id": "parent-group", "element_ids": []}]) or d["slides"][0]["groups"][0].update(parent_id="parent-group"))
    add("remove group reparents children", [op("group", "remove", "group-1")])
    add("insert independent element", [op("element", "insert", "element-3", {**deepcopy(rect), "id": "element-3", "x": 500})])
    add("duplicate element with new identity", [op("element", "duplicate", "element-1", {"id": "element-3", "x": 100})])
    add("update unknown field rejected", [op("element", "update", "element-1", {"unknown": 1})])
    add("same numeric free point preserves route", [op("connection", "update", "edge-1", {"source_id": None, "source_point": {"x": 110, "y": 60}})])
    fragment = {"id": "fragment-root", "elements": [{**deepcopy(rect), "id": "fragment-element"}], "groups": [{"id": "fragment-root", "element_ids": ["fragment-element"]}]}
    add("insert owned scene fragment", [op("fragment", "insert", "fragment-root", fragment=fragment)])
    add("remove owned scene fragment", [op("fragment", "remove", "group-1")])
    add("locked fragment cannot be removed", [op("fragment", "remove", "group-1")], lambda d: d["slides"][0]["elements"][0].update(locked=True))
    add("fragment members must be rooted", [op("fragment", "insert", "fragment-root", fragment={**deepcopy(fragment), "groups": [{"id": "fragment-root", "element_ids": []}]})])
    destination = ROOT / "internal/document/testdata/python-operations.json"
    destination.write_text(json.dumps(cases, ensure_ascii=False, indent=2) + "\n")
    print(json.dumps({"cases": len(cases), "valid": sum(c["valid"] for c in cases)}))


if __name__ == "__main__":
    main()
