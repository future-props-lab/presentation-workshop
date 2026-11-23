import pytest
from pptx import Presentation
from pptx.util import Inches, Pt
from fpl_presentation.business.exchange.pptx_import import read_pptx

@pytest.mark.parametrize('baseline,scale', [(None, 1), (0, 1), (30000, 0.65), (-25000, 0.65)])
def test_import_native_text_size_matches_displayed_size(tmp_path, baseline, scale):
    deck = Presentation()
    page = deck.slides.add_slide(deck.slide_layouts[6])
    run = page.shapes.add_textbox(Inches(1), Inches(1), Inches(5), Inches(1)).text_frame.paragraphs[0].add_run()
    run.text = 'k'
    run.font.name = 'Arial'
    run.font.size = Pt(10)
    if baseline is not None:
        run._r.get_or_add_rPr().set('baseline', str(baseline))
    target = tmp_path / 'external.pptx'
    deck.save(target)
    imported = read_pptx(target.read_bytes(), 'external').document
    restored = imported.slides[0].elements[0].paragraphs[0].runs[0]
    assert restored.size == pytest.approx(10 / 0.75 * scale)
