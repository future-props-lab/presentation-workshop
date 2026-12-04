"""One-shot, credential-free OOXML/image codec. stdin/stdout JSON, schema 1.

No HTTP listener, database, application runtime, task queue or remote model is
loaded. The caller owns cancellation and creates a private working directory.
"""
import base64
import io
import hashlib
import json
import math
import os
from pathlib import Path
import sys
import tempfile
from uuid import UUID

# -I ignores ambient PYTHONPATH and user site packages. Load only this engine.
sys.path.insert(0,str(Path(__file__).resolve().parent))

from PIL import Image, ImageOps
from fpl_presentation_codec.business.schemas.document import PresentationDocument
from fpl_presentation_codec.business.pptx_export import write_pptx
from fpl_presentation_codec.business.exchange.pptx_import import read_pptx
from fpl_presentation_codec.runtime.files.svg import normalize_svg

MAX = 100 * 1024 * 1024


def decode64(value):
    if not isinstance(value,str) or len(value) > (MAX+2)//3*4:
        raise ValueError("bounded content required")
    return base64.b64decode(value,validate=True)


def encode(body):
    document = PresentationDocument.model_validate(body["document"])
    if document.template is not None:
        raise ValueError("resolved document required")
    vectors = [e for s in document.slides for e in s.elements if not e.hidden and e.kind in {"vector","formula"}]
    if len(vectors)>512 or sum(e.width*e.height*min(2,4096/max(e.width,e.height))**2 for e in vectors)>64_000_000:
        return {"error":{"status":413,"code":"export_too_large","detail":"导出矢量兼容图总量过大，请拆分文稿"}}
    total = normalized = 0
    media = {e.asset_id for s in document.slides for e in s.elements if e.kind in {"audio","video"}}
    with tempfile.TemporaryDirectory(prefix="ooxml-",dir=".") as temporary:
        root = Path(temporary)
        images,types = {},{}
        assets = body.get("assets",{})
        if not isinstance(assets,dict) or len(assets)>5000:
            raise ValueError("invalid assets")
        for index,(identity,asset) in enumerate(assets.items()):
            content = decode64(asset["content"])
            total += len(content)
            if total > MAX:
                raise ValueError("input limit")
            types[identity] = asset["mime_type"]
            source = root/f"asset-{index}.source"
            source.write_bytes(content)
            if identity in media:
                images[identity] = source
                continue
            target = root/f"asset-{index}.png"
            if asset["mime_type"] == "image/svg+xml":
                import resvg_py
                vector = normalize_svg(content.decode())
                target.with_suffix(".svg").write_text(vector["svg"])
                factor = min(1,512/max(vector["width"],vector["height"]))
                target.write_bytes(resvg_py.svg_to_bytes(svg_string=vector["svg"],width=max(1,round(vector["width"]*factor)),height=max(1,round(vector["height"]*factor))))
            else:
                with Image.open(io.BytesIO(content)) as image:
                    if image.width*image.height>25_000_000:
                        raise ValueError("pixel limit")
                    image.seek(0)
                    with ImageOps.exif_transpose(image) as transposed:
                        with transposed.convert("RGBA") as rgba:
                            rgba.save(target,"PNG")
            normalized += target.stat().st_size
            if normalized>MAX:
                raise ValueError("normalized image limit")
            images[identity] = target
        target = root/"result.pptx"
        write_pptx(document,images,target,media_types=types)
        if target.stat().st_size>MAX:
            raise ValueError("output limit")
        return {"content":base64.b64encode(target.read_bytes()).decode()}


def decode(body):
    content = decode64(body["content"])
    seed = hashlib.sha256(content).digest()
    # These are temporary codec-local aliases, not persistent business IDs.
    # Re-decoding the same upload must not alter the caller's import receipt.
    counter = 0
    def local_identity():
        nonlocal counter
        counter += 1
        digest = hashlib.sha256(seed + counter.to_bytes(8,"big")).digest()[:16]
        return UUID(bytes=digest,version=4)
    from fpl_presentation_codec.business.exchange import pptx_import, pptx_appearance
    pptx_import.uuid4 = pptx_appearance.uuid4 = local_identity
    parsed = read_pptx(content,body["title"])
    assets = {}
    total = 0
    for identity,asset in parsed.assets.items():
        total += len(asset.content)
        if total>MAX:
            raise ValueError("decoded asset limit")
        assets[identity] = {"filename":asset.filename,"mime_type":asset.mime_type,"content":base64.b64encode(asset.content).decode()}
    return {"title":parsed.title,"document":parsed.document.model_dump(mode="json"),"issues":[i.model_dump(mode="json") for i in parsed.issues],"assets":assets}


def main():
    os.umask(0o077)
    raw = sys.stdin.buffer.read(160*1024*1024+1)
    if len(raw)>160*1024*1024:
        raise ValueError("request limit")
    body = json.loads(raw)
    if body.get("schema_version") != 1 or body.get("operation") not in {"encode","decode"}:
        raise ValueError("invalid codec protocol")
    result = encode(body) if body["operation"] == "encode" else decode(body)
    # A packaging regression must fail closed rather than loading a backend.
    if any(name.split(".")[0] in {"sqlalchemy","fastapi","httpx","fpl_core","fpl_presentation"} for name in sys.modules):
        raise RuntimeError("codec dependency boundary")
    sys.stdout.write(json.dumps({"schema_version":1,**result},ensure_ascii=False,separators=(",",":"),allow_nan=False))


if __name__ == "__main__":
    try:
        main()
    except Exception:
        # No paths, source contents, account IDs or dependency error strings.
        sys.stdout.write('{"schema_version":1,"error":{"status":422,"code":"invalid_presentation_file","detail":"文稿文件、图片或结构不受支持"}}')
