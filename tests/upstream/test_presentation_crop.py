import json
from pathlib import Path
import pytest
from fpl_presentation.business.image_crop import cover_crop, pptx_crop
from fpl_presentation.business.projects import PresentationError
CASES = json.loads((Path(__file__).parents[2] / 'tests/fixtures/presentation_crop_cases.json').read_text())

@pytest.mark.parametrize('case', CASES, ids=lambda case: case['name'])
def test_shared_crop_vectors(case):
    result = cover_crop(*case['image'], *case['frame'], case['crop'])
    assert result == pytest.approx(case['expected'])
    width, height = case['image']
    visible_w = width * (1 - result['left'] - result['right'])
    visible_h = height * (1 - result['top'] - result['bottom'])
    assert case['frame'][0] / visible_w == pytest.approx(case['frame'][1] / visible_h)
    for side in result:
        assert result[side] >= case['crop'][side] - 1e-12
    assert pptx_crop(*case['image'], *case['frame'], case['crop']) == pytest.approx(result)

def test_extreme_crop_precision_reports_an_error():
    with pytest.raises(PresentationError, match='比例过于极端') as error:
        pptx_crop(10000, 1, 1, 10000, dict.fromkeys(['left', 'right', 'top', 'bottom'], 0))
    assert error.value.status == 422
    assert error.value.code == 'export_crop_precision'
