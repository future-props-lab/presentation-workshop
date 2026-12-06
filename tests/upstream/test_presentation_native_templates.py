import json
from fpl_presentation.business.schemas.document import PresentationDocument
from fpl_presentation.business.templates.resolver import resolve_document

def test_native_override_keeps_required_null_fields_and_matches_web_fixture():
    from pathlib import Path
    case = json.loads((Path(__file__).parents[2] / 'tests/fixtures/presentation_native_template_cases.json').read_text())
    source = PresentationDocument.model_validate(case['document'])
    source.template_overrides.layouts['content'] = source.template.snapshot.layouts['content'].model_copy(deep=True)
    result, _ = resolve_document(source)
    actual = [{'elements': [{key: getattr(e, key) for key in ('id', 'x', 'y', 'width', 'height', 'rotation', 'hidden', 'locked')} | {'text': ''.join((r.text for p in e.paragraphs for r in p.runs))} for e in s.elements], 'groups': [g.model_dump(mode='json') for g in s.groups]} for s in result.slides]
    assert actual == case['resolved']
