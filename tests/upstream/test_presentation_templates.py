import json
from pathlib import Path
from fpl_presentation.business.schemas.document import PresentationDocument
from fpl_presentation.business.templates.resolver import materialize, resolve_document
FIXTURE = Path(__file__).parents[2] / 'tests/fixtures/presentation_template_cases.json'

def test_shared_master_fixtures():
    for case in json.loads(FIXTURE.read_text()):
        source = PresentationDocument.model_validate(case['document'])
        before = source.model_dump()
        result, issues = resolve_document(source)
        assert [[''.join((r.text for p in e.paragraphs for r in p.runs)) for e in s.elements if e.id.startswith('master-')] for s in result.slides] == case['texts']
        assert [i['code'] for i in issues] == case['issues']
        assert source.model_dump() == before
        assert result.template is None
        assert result.slides[0].notes == source.slides[0].notes
        assert len({e.id for s in result.slides for e in s.elements}) == sum((len(s.elements) for s in result.slides))
        assert all((e.locked for s in result.slides for e in s.elements if e.id.startswith('master-')))

def test_toc_continuations_rename_reorder_and_materialize():
    document = PresentationDocument.model_validate(json.loads(FIXTURE.read_text())[0]['document'])
    document.template.snapshot.layouts['toc'].toc_capacity = 1
    document.slides[0].page_type = 'toc'
    document.slides[0].toc_offset = 0
    document.slides[1].page_type = 'toc'
    document.slides[1].toc_offset = 1
    document.chapters[0].title = '改名章节'
    resolved, issues = resolve_document(document)
    assert not any((i['code'] == 'toc_overflow' for i in issues))
    assert any(('改名章节' in r.text for e in resolved.slides[0].elements for p in e.paragraphs for r in p.runs))
    document.slides.reverse()
    resolved, _ = resolve_document(document)
    assert any(('第二章    10' == r.text for s in resolved.slides for e in s.elements for p in e.paragraphs for r in p.runs))
    detached = materialize(document)
    assert detached.template is None
    assert all((not e.locked for s in detached.slides for e in s.elements if e.id.startswith('native-master-')))
    assert detached.chapters == document.chapters
    assert detached.slides[0].notes == document.slides[0].notes
