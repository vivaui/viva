# Generates VivaTestLigature-Regular.ttf: a fixed-pitch font of 600 units whose
# contextual alternates (calt) replace "]#" with one glyph two cells wide, as
# Maple Mono does. "]" is a bar at the left of its cell, "#" a bar at the right
# of its own, and the ligature a horizontal bar across both, so the pixels tell
# which was drawn.
#
#   python3 ligature_font.py VivaTestLigature-Regular.ttf
import sys

from fontTools.feaLib.builder import addOpenTypeFeaturesFromString
from fontTools.fontBuilder import FontBuilder
from fontTools.pens.ttGlyphPen import TTGlyphPen
from fontTools.ttLib.tables.O_S_2f_2 import Panose


def box(left, bottom, right, top):
    pen = TTGlyphPen(None)
    pen.moveTo((left, bottom))
    pen.lineTo((left, top))
    pen.lineTo((right, top))
    pen.lineTo((right, bottom))
    pen.closePath()
    return pen.glyph()


def empty():
    return TTGlyphPen(None).glyph()


order = [".notdef", "space", "bracketright", "numbersign", "bracketright_numbersign.liga"]
builder = FontBuilder(1000, isTTF=True)
builder.setupGlyphOrder(order)
builder.setupCharacterMap({0x20: "space", 0x23: "numbersign", 0x5D: "bracketright"})
builder.setupGlyf({
    ".notdef": box(50, 0, 550, 700),
    "space": empty(),
    "bracketright": box(80, 0, 200, 700),
    "numbersign": box(400, 0, 520, 700),
    "bracketright_numbersign.liga": box(0, 300, 1200, 420),
})
# Advance and left side bearing (the xMin of each outline).
metrics = {
    ".notdef": (600, 50),
    "space": (600, 0),
    "bracketright": (600, 80),
    "numbersign": (600, 400),
    "bracketright_numbersign.liga": (1200, 0),
}
builder.setupHorizontalMetrics(metrics)
builder.setupHorizontalHeader(ascent=800, descent=-200)
builder.setupNameTable({"familyName": "Viva Test Ligature", "styleName": "Regular"})
# A monospaced panose (bProportion 9), so the font is listed as fixed-pitch.
panose = Panose()
panose.bFamilyType, panose.bProportion = 2, 9
builder.setupOS2(sTypoAscender=800, sTypoDescender=-200, usWinAscent=800, usWinDescent=200,
                 panose=panose)
builder.setupPost(isFixedPitch=1)
addOpenTypeFeaturesFromString(builder.font, """
languagesystem DFLT dflt;
languagesystem latn dflt;
feature calt { sub bracketright numbersign by bracketright_numbersign.liga; } calt;
""")
builder.save(sys.argv[1])
