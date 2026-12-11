"""Explicit maintenance extraction of this provider's pure OOXML codec.

Runtime imports only the generated codec package, never the archived app. Go
owns accounts, storage, mapping, template expansion, receipts and policy. The
Python package owns PowerPoint decoding, DrawingML encoding and image pixels.
"""
import ast
import hashlib
import json
from pathlib import Path

ROOT = Path(__file__).resolve().parents[1]
SOURCE = ROOT / "maintenance/reference-python/python/fpl_presentation"
TARGET = ROOT / "engines/presentation/fpl_presentation_codec"


def main():
    files = [f"business/{name}.py" for name in (
        "pptx_export", "pptx_appearance", "pptx_media", "pptx_objects", "pptx_paths",
        "pptx_playback", "pptx_scene", "pptx_styles", "pptx_text", "image_crop",
        "native_shapes", "visible_scene", "connection_labels", "connection_routes", "project_errors")]
    files += [str(path.relative_to(SOURCE)) for path in sorted((SOURCE/"business/schemas").glob("*.py")) if path.stem not in {"__init__", "operations"}]
    files += ["business/templates/schema.py", "business/templates/scenes.py", "business/exchange/pptx_import.py", "business/exchange/pptx_appearance.py", "business/exchange/contracts.py", "runtime/files/svg.py"]
    manifest = {}
    for relative in files:
        raw = (SOURCE/relative).read_text()
        raw = raw.replace("from fpl_presentation.business.projects import PresentationError", "from fpl_presentation.business.project_errors import PresentationError")
        raw = raw.replace("fpl_presentation.","fpl_presentation_codec.")
        if relative == "business/pptx_export.py":
            raw = raw.replace("from fpl_presentation_codec.business.templates.resolver import resolve_document\n", "")
            # Template expansion and TOC policy are now performed by Go before
            # admitting a bounded encoding request. This codec rejects bindings.
            start = raw.index("    document, issues = resolve_document(document)")
            end = raw.index("    deck = Presentation()",start)
            raw = raw[:start] + "    if document.template is not None:\n        raise ValueError('codec requires a resolved document')\n" + raw[end:]
        destination = TARGET/relative
        destination.parent.mkdir(parents=True,exist_ok=True)
        destination.write_text(raw)
        manifest[relative] = hashlib.sha256(raw.encode()).hexdigest()
    # The ZIP codec is deliberately bounded and does not expose business package
    # import/export use cases. Go owns native .fplppt packages.
    source = SOURCE/"business/exchange/archives.py"
    tree = ast.parse(source.read_text())
    checked = next(n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name == "checked_archive")
    raw = "import io\nimport zipfile\nfrom pathlib import PurePosixPath\nfrom fpl_presentation_codec.business.project_errors import PresentationError\nMAX_BYTES = 100 * 1024 * 1024\n\n" + ast.unparse(checked)+"\n"
    (TARGET/"business/exchange/archives.py").write_text(raw)
    manifest["business/exchange/archives.py"] = hashlib.sha256(raw.encode()).hexdigest()
    for path in [TARGET,*[p for p in TARGET.rglob("*") if p.is_dir()]]:
        if "__pycache__" not in path.parts:
            (path/"__init__.py").write_text("")
    for path in TARGET.rglob("*.py"):
        for node in ast.walk(ast.parse(path.read_text())):
            modules = [node.module or ""] if isinstance(node,ast.ImportFrom) else [n.name for n in node.names] if isinstance(node,ast.Import) else []
            for module in modules:
                if module.split(".")[0] in {"sqlalchemy","fastapi","httpx","fpl_core","fpl_presentation","requests"}:
                    raise ValueError(f"business/runtime dependency in codec: {module}")
    (TARGET.parent/"source-manifest.json").write_text(json.dumps({"source":"python-baseline-2026-12-03","purpose":"bounded OOXML and image codec; no backend delegation","sha256":manifest},indent=2)+"\n")
    print(json.dumps({"codec_modules":len(manifest)}))


if __name__ == "__main__":
    main()
