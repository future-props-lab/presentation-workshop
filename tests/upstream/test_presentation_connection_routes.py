import copy
import json
from pathlib import Path
import pytest
from pydantic import ValidationError
from fpl_presentation.business.connection_routes import checked_waypoints, follow_connection
from fpl_presentation.business.schemas.scene import PresentationConnection
VECTORS = json.loads((Path(__file__).parents[2] / 'tests/fixtures/presentation_connection_routes.json').read_text())

@pytest.mark.parametrize('vector', VECTORS, ids=lambda v: v['name'])
def test_follow_web_vectors(vector):
    before = {'elements': vector['elements'], 'connections': [vector['edge']]}
    after = copy.deepcopy(before)
    for node in after['elements']:
        node.update(next((c for c in vector['changes'] if c['id'] == node['id']), {}))
    result = follow_connection(before, after, after['connections'][0])
    assert result['waypoints'] == vector['expected']
    assert before['connections'][0] == vector['edge']

def test_offset_defaults_and_limits():
    assert PresentationConnection(id='e', source_id='a', target_id='b').source_offset == 0.5
    for value in (-0.1, 1.1, float('nan'), float('inf')):
        with pytest.raises(ValidationError):
            PresentationConnection(id='e', source_id='a', target_id='b', target_offset=value)
    with pytest.raises(ValueError, match='32'):
        checked_waypoints([{'x': i, 'y': i % 2} for i in range(35)])
