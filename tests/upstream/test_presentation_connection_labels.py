import json
from pathlib import Path
import pytest
from pydantic import ValidationError
from fpl_presentation.business.connection_labels import label_layout
from fpl_presentation.business.schemas.scene import PresentationConnection
VECTORS = json.loads((Path(__file__).parents[2] / 'tests/fixtures/presentation_connection_labels.json').read_text())

@pytest.mark.parametrize('vector', VECTORS, ids=lambda v: v['name'])
def test_label_layout_matches_web(vector):
    assert label_layout(vector['points'], vector['label'], vector.get('position'), vector.get('offset'), vector.get('font_size', 16)) == vector['expected']

def test_label_defaults_are_additive_and_coordinates_are_validated():
    old = {'id': 'e', 'source_id': 'a', 'target_id': 'b', 'label': '旧文字'}
    edge = PresentationConnection.model_validate(old)
    assert edge.label_position is None and edge.label_offset is None
    assert edge.label_font_size is None and edge.arrow_size is None
    assert old == {'id': 'e', 'source_id': 'a', 'target_id': 'b', 'label': '旧文字'}
    for value in (-0.1, 1.1, float('nan'), float('inf')):
        with pytest.raises(ValidationError):
            PresentationConnection.model_validate({**old, 'label_position': value})
    with pytest.raises(ValidationError):
        PresentationConnection.model_validate({**old, 'label_offset': {'x': 10001, 'y': 0}})
    value = {**old, 'label_position': 0.25, 'label_offset': {'x': 4, 'y': -30}}
    assert PresentationConnection.model_validate(value).model_dump()['label_offset'] == {'x': 4, 'y': -30}
    for size in (5, 73, float('nan'), float('inf')):
        with pytest.raises(ValidationError):
            PresentationConnection.model_validate({**old, 'label_font_size': size})
    with pytest.raises(ValidationError):
        PresentationConnection.model_validate({**old, 'arrow_size': 'tiny'})
