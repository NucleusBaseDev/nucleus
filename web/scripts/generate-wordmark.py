#!/usr/bin/env python3
"""Regenerate the outlined Nucleus wordmark from Inter Display Black 4.001.

Use the exact OTF identified by the hash below and the SIL OFL 1.1 license in
web/public/inter-OFL.txt. From the repository root, run:

  uv run --with 'fonttools==4.69.1' python web/scripts/generate-wordmark.py /path/to/InterDisplay-Black.otf

Pass --check to compare the generated outputs without writing them. FontTools
and the font are development inputs only; neither is loaded by the product.
"""

import argparse
import hashlib
import re
from pathlib import Path

from fontTools.pens.svgPathPen import SVGPathPen
from fontTools.pens.transformPen import TransformPen
from fontTools.ttLib import TTFont

ROOT = Path(__file__).resolve().parents[2]
FONT_SHA256 = '84ca5a51b3303c01b48cdd271637d3d20c263e09d00ec0ff2a945f122492a4d0'
TS = ROOT / 'web/src/ui/wordmark.ts'
HTML = ROOT / '_bmad-output/planning-artifacts/ux-designs/ux-nucleus-2026-11-25/mockups/logo-n-options.html'
LICENSE = ROOT / 'web/public/inter-OFL.txt'


def make_glyphs(font_path):
    if hashlib.sha256(font_path.read_bytes()).hexdigest() != FONT_SHA256:
        raise SystemExit('Expected Inter Display Black 4.001 (git-9221beed3); font SHA-256 does not match.')
    font = TTFont(font_path)
    glyphset = font.getGlyphSet()
    cmap = font.getBestCmap()
    glyphs, origin = [], 0
    for char in 'NUCLEUS':
        name = cmap[ord(char)]
        pen = SVGPathPen(glyphset)
        glyphset[name].draw(TransformPen(pen, (1, 0, 0, -1, 0, 1514)))
        glyphs.append((pen.getCommands(), origin))
        origin += font['hmtx'][name][0]
    if origin != 9769:
        raise SystemExit('Unexpected wordmark advance width.')
    return glyphs


def typescript(glyphs):
    lines = [
        '/** NUCLEUS outlines derived from Inter Display Black 4.001; SIL OFL 1.1.',
        ' * Copyright 2016 The Inter Project Authors. License: /inter-OFL.txt.',
        ' * Reproduce using web/scripts/generate-wordmark.py; no font is loaded at runtime.',
        ' */',
        'export const WORDMARK_EM = 2048',
        'export const WORDMARK_HEIGHT = 1538',
        'export const WORDMARK_ADVANCE = 9769',
        'export const WORDMARK_GLYPHS = [',
    ]
    lines.extend(f"  {{ path: '{path}', origin: {origin} }}," for path, origin in glyphs)
    return '\n'.join([*lines, '] as const', ''])


def group(glyphs, x, y, width, size):
    scale = size / 2048
    tracking = (width / scale - 9769) / 6
    top = y - 1538 * scale / 2
    paths = ''.join(
        f'<path d="{path}" transform="translate({origin + index * tracking:.6f} 0)"/>'
        for index, (path, origin) in enumerate(glyphs)
    )
    return f'<g class="wm" transform="translate({x} {top:.6f}) scale({scale:.9f})">{paths}</g>'


def reference(glyphs, text):
    notice = '<template id="inter-ofl-notice">\n' + LICENSE.read_text() + '</template>'
    if '<template id="inter-ofl-notice">' in text:
        text, count = re.subn(r'<template id="inter-ofl-notice">.*?</template>', lambda _: notice, text, count=1, flags=re.S)
        if count != 1:
            raise SystemExit('Unable to update the embedded license.')
    else:
        text = text.replace('<head>', '<head>' + notice, 1)
    pattern = r'<path class="wm"[^>]*/>|<g class="wm"[^>]*>.*?</g>'
    counts = {'rail': 0, 'login': 0}
    def replace(match):
        fragment = match.group()
        if 'translate(31 ' in fragment:
            counts['rail'] += 1
            return group(glyphs, 31, 11, 72, 13.5)
        if 'translate(48 ' in fragment:
            counts['login'] += 1
            return group(glyphs, 48, 18, 130, 26)
        raise SystemExit('Unrecognized reference lockup geometry.')
    text = re.sub(pattern, replace, text, flags=re.S)
    if counts != {'rail': 16, 'login': 16}:
        raise SystemExit(f'Expected 16 rail and 16 login lockups; found {counts}.')
    return text


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('font', type=Path)
    parser.add_argument('--check', action='store_true')
    args = parser.parse_args()
    glyphs = make_glyphs(args.font)
    outputs = {TS: typescript(glyphs), HTML: reference(glyphs, HTML.read_text())}
    if args.check:
        changed = [str(path.relative_to(ROOT)) for path, content in outputs.items() if path.read_text() != content]
        if changed:
            raise SystemExit('Generated wordmark differs: ' + ', '.join(changed))
        print('Wordmark outlines and embedded license match the source font.')
    else:
        for path, content in outputs.items():
            path.write_text(content)
        print('Generated app and 32 reference wordmarks.')


if __name__ == '__main__':
    main()
