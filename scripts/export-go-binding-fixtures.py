"""Synthetic oracle for reviewed pure template transforms; no storage or servers.

The selected legacy functions receive an in-memory library with two read methods.
No database module is imported and no persistent business state is accessed.
"""
import ast
import asyncio
from copy import deepcopy
from datetime import datetime, timezone
import hashlib
import json
from pathlib import Path
from types import SimpleNamespace

from fpl_presentation.business.project_errors import PresentationError
from fpl_presentation.business.schemas.document import PresentationDocument, PresentationProjectOut
from fpl_presentation.business.templates.contracts import TemplateChangeIn, TemplateChangePreview, PresentationTemplateOut
from fpl_presentation.business.templates.scenes import PresentationLayoutSource, TemplateScene, TemplateSemantic
from fpl_presentation.business.templates.schema import TemplateBinding, effective_template
from fpl_presentation.business.templates.resolver import element, materialize, resolve_document
from fpl_presentation.runtime.revisions import RevisionConflictError

ROOT = Path(__file__).resolve().parents[1]


def selected(relative, names, scope):
    path = ROOT / "maintenance/reference-python/python/fpl_presentation/business/templates" / relative
    nodes = [n for n in ast.parse(path.read_text()).body if isinstance(n, (ast.FunctionDef, ast.AsyncFunctionDef)) and n.name in names]
    if len(nodes) != len(names):
        raise ValueError("review pure oracle function set before exporting")
    exec(compile(ast.Module(body=nodes, type_ignores=[]), str(path), "exec"), scope)


async def main():
    scope = dict(PresentationError=PresentationError, PresentationDocument=PresentationDocument, TemplateBinding=TemplateBinding,
                 TemplateChangePreview=TemplateChangePreview, TemplateScene=TemplateScene, TemplateSemantic=TemplateSemantic,
                 PresentationLayoutSource=PresentationLayoutSource, effective_template=effective_template, element=element,
                 materialize=materialize, resolve_document=resolve_document, RevisionConflictError=RevisionConflictError,
                 hashlib=hashlib, json=json)
    selected("legacy.py", {"native_layout", "preserve_legacy_overrides"}, scope)
    selected("layout_application.py", {"apply_layouts"}, scope)
    selected("binding.py", {"preview_change"}, scope)
    stamp = datetime(2026, 1, 1, tzinfo=timezone.utc)
    rect = {"id":"body", "kind":"rect", "x":64,"y":240,"width":100,"height":80,"rotation":0,"locked":False,
            "fill":"#FFFFFF","stroke":"#000000","stroke_width":1,"paragraphs":[],"asset_id":None,"crop":{"left":0,"right":0,"top":0,"bottom":0}}
    title = {**deepcopy(rect), "id":"title", "kind":"text", "paragraphs":[{"runs":[{"text":"Keep body text","font":"Arial","size":24,"color":"#000000","bold":False,"italic":False,"underline":False}],"align":"left","line_height":1.2,"bullet":False}]}
    base = {"version":3,"width":1280,"height":720,"slides":[{"id":"page","background":"#FFFFFF","notes":"Keep notes","elements":[title,rect]}]}
    request = {"expected_revision":0,"template_id":"target","template_revision":2,"mappings":[{"slide_id":"page","title":"Chosen title","title_element_ids":["title"]}]}
    cases = []

    async def add(name, mutate=lambda d,r,t: None):
        value, body, target = deepcopy(base), deepcopy(request), {"id":"target","title":"Synthetic target","description":"","definition":{},"revision":2,"created_at":stamp,"updated_at":stamp}
        mutate(value,body,target)
        definition = target["definition"]
        if "layouts" in definition:
            for page in ("cover","toc","section","content","ending"):
                definition["layouts"].setdefault(page,{})
        doc = PresentationDocument.model_validate(value)
        project = PresentationProjectOut(id="project",title="Synthetic",document=doc,revision=0,created_at=stamp,updated_at=stamp)
        target = PresentationTemplateOut.model_validate(target)
        body = TemplateChangeIn.model_validate(body)
        class Library:
            projects = SimpleNamespace(get=None)
            async def get(self, kind, identity):
                assert kind == "templates" and identity == "target"
                return target
        library = Library()
        async def get_project(identity):
            assert identity == "project"
            return project
        library.projects = SimpleNamespace(get=get_project)
        case = dict(name=name,document=doc.model_dump(mode="json"),request=body.model_dump(mode="json"),target=target.model_dump(mode="json"))
        try:
            _, preview = await scope["preview_change"](library,"project",body)
            case.update(valid=True,expected=preview.model_dump(mode="json"))
        except (PresentationError,ValueError,RevisionConflictError) as error:
            case.update(valid=False,code=getattr(error,"code","validation_error"))
        cases.append(case)

    await add("first bind removes only explicitly selected title")
    await add("first bind requires per-page confirmation",lambda d,r,t:r.update(mappings=[]))
    await add("shape cannot be converted to title",lambda d,r,t:r["mappings"][0].update(title_element_ids=["body"]))
    await add("grouped title cannot be removed",lambda d,r,t:d["slides"][0].update(groups=[{"id":"group","element_ids":["title"]}]))
    await add("connected title cannot be removed",lambda d,r,t:d["slides"][0].update(connections=[{"id":"edge","source_id":"title","target_id":"body"}]))
    await add("animated title cannot be removed",lambda d,r,t:d["slides"][0].update(animations=[{"id":"animation","element_id":"title"}]))
    await add("duplicate page mapping rejected",lambda d,r,t:r["mappings"].append(deepcopy(r["mappings"][0])))
    await add("dimensions cannot resize body",lambda d,r,t:t["definition"].update(width=1920))

    def bound(d,r,t):
        d.update(version=4,template={"template_id":"target","template_revision":1,"name":"Prior","snapshot":{}})
        r.update(action="update",mappings=[])

    await add("update preserves all body objects",bound)
    await add("unbind materializes editable master",lambda d,r,t:(bound(d,r,t),r.update(action="unbind")))
    await add("update cannot switch source silently",lambda d,r,t:(bound(d,r,t),d["template"].update(template_id="other")))
    await add("legacy override converted to native scene",lambda d,r,t:(bound(d,r,t),d.update(template_overrides={"layouts":{"content":{}},"fixed":[{"id":"custom","kind":"text","text":"Fixed"}]}),t["definition"].update(version=2)))

    def layout(d,r,t):
        bound(d,r,t)
        prototype = {**deepcopy(title),"id":"prototype","x":800,"y":300,"width":400,"height":100,"paragraphs":[{"runs":[{"text":"Do not insert","font":"Consolas","size":40,"color":"#FF0000","bold":True,"italic":False,"underline":False}],"align":"right","line_height":1.5,"bullet":False}]}
        t["definition"].update(version=2,layouts={"content":{"defaults":{"elements":[prototype]}}})
        r.update(action="layout",layout_mappings=[{"slide_id":"page","page_type":"content","objects":[{"element_id":"title","default_id":"prototype"}]}])
    await add("explicit geometry preserves text and notes",layout)
    await add("explicit geometry with chosen text style",lambda d,r,t:(layout(d,r,t),r.update(apply_text_style=True)))
    await add("layout type mismatch rejected",lambda d,r,t:(layout(d,r,t),r["layout_mappings"][0]["objects"][0].update(element_id="body")))
    await add("unmapped content and overlap diagnostic",lambda d,r,t:(layout(d,r,t),d["slides"][0]["elements"][1].update(x=850,y=310)))
    await add("layout overflow diagnostic",lambda d,r,t:(layout(d,r,t),t["definition"]["layouts"]["content"]["defaults"]["elements"][0].update(x=1200)))
    destination = ROOT / "internal/document/testdata/python-binding.json"
    destination.write_text(json.dumps(cases,ensure_ascii=False,indent=2)+"\n")
    print(json.dumps({"cases":len(cases),"valid":sum(c["valid"] for c in cases)}))


if __name__ == "__main__":
    asyncio.run(main())
