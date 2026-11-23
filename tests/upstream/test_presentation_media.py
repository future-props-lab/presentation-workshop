import pytest
from fpl_presentation.runtime.files.svg import normalize_svg, tint_svg
SVG = '<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24"><path fill="#123456" d="M0 0 L24 0 L12 24 Z"/></svg>'

def test_svg_normalization_and_tint():
    result = normalize_svg(SVG)
    assert result['width'] == result['height'] == 24
    assert result['monochrome']
    assert '#ff0000' in tint_svg(SVG, '#ff0000')
    assert normalize_svg(result['svg']) == result

@pytest.mark.parametrize('child', ['<script>alert(1)</script>', '<image href="https://example.com/a.png"/>', '<path onload="alert(1)"/>', '<use href="file:///tmp/x"/>', '<foreignObject/>', '<text>x</text>', '<filter/>', '<g id="a"><use href="#a"/></g>', '<path fill="url(https://example.com/a)"/>'])
def test_svg_rejects_unsupported_content(child):
    with pytest.raises(ValueError):
        normalize_svg(f'<svg viewBox="0 0 24 24">{child}</svg>')

@pytest.mark.parametrize('bad', ['<!DOCTYPE svg [<!ENTITY a "hello">]><svg width="2" height="2">&a;</svg>', '<svg viewBox="0 0 NaN 2"/>', '<svg viewBox="0 0 1 1"><use href="#missing"/></svg>'])
def test_svg_rejects_entities_invalid_size_and_missing_references(bad):
    with pytest.raises(ValueError):
        normalize_svg(bad)

def test_svg_gradients_masks_and_multicolor_are_preserved():
    svg = '<svg viewBox="0 0 10 10"><defs><linearGradient id="g"><stop stop-color="red"/><stop offset="1" stop-color="blue"/></linearGradient><mask id="m"><rect width="10" height="10" fill="white"/></mask></defs><rect width="10" height="10" fill="url(#g)" mask="url(#m)"/></svg>'
    result = normalize_svg(svg)
    assert not result['monochrome']
    assert 'mask="url(#m)"' in result['svg']
    with pytest.raises(ValueError, match='多色'):
        tint_svg(svg, '#FF0000')

def test_svg_rejects_exponentially_expanded_references():
    groups = ['<g id="g0"><rect width="1" height="1"/></g>']
    for index in range(1, 20):
        groups.append(f'<g id="g{index}"><use href="#g{index - 1}"/><use href="#g{index - 1}"/></g>')
    with pytest.raises(ValueError, match='过于复杂'):
        normalize_svg('<svg viewBox="0 0 10 10"><defs>' + ''.join(groups) + '</defs><use href="#g19"/></svg>')

def test_monochrome_outline_tint_keeps_transparent_fill():
    import io
    import resvg_py
    from PIL import Image
    source = '<svg viewBox="0 0 24 24" fill="none" stroke="#123456" stroke-width="2"><rect x="3" y="3" width="18" height="18"/></svg>'
    tinted = tint_svg(source, '#FF0000')
    assert 'fill="none"' in tinted
    png = resvg_py.svg_to_bytes(svg_string=tinted, width=96, height=96)
    image = Image.open(io.BytesIO(png)).convert('RGBA')
    assert image.getpixel((48, 48))[3] == 0
    assert image.getpixel((12, 48)) == (255, 0, 0, 255)
