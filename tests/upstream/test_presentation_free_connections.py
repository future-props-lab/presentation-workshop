import pytest
from pydantic import ValidationError
from fpl_presentation.business.schemas.scene import PresentationConnection

@pytest.mark.parametrize('invalid', [{}, {'source_id': 'a', 'target_id': 'a'}, {'source_id': 'a', 'source_point': {'x': 1, 'y': 2}, 'target_id': 'b'}, {'source_point': {'x': float('nan'), 'y': 0}, 'target_id': 'b'}, {'source_point': {'x': 10001, 'y': 0}, 'target_id': 'b'}])
def test_endpoint_is_one_binding_or_finite_point(invalid):
    with pytest.raises(ValidationError):
        PresentationConnection(id='bad', **invalid)
