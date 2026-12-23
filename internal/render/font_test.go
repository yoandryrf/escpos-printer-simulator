package render

import (
	"testing"
	"unicode"

	"golang.org/x/text/encoding/charmap"
)

// TestFontsCoverCodePages checks that one of the embedded fonts has a glyph for every printable
// character of the supported ESC t code pages, and that their advances match the printer cells.
func TestFontsCoverCodePages(t *testing.T) {
	fontOnce.Do(loadFonts)
	for _, cm := range []*charmap.Charmap{charmap.CodePage437, charmap.CodePage850, charmap.Windows1252,
		charmap.CodePage866, charmap.CodePage852, charmap.CodePage858} {
		for c := 0x20; c < 0x100; c++ {
			r := cm.DecodeByte(byte(c))
			if !unicode.IsPrint(r) || r == unicode.ReplacementChar {
				continue
			}
			main, _ := fonts[0].font.GlyphIndex(nil, r)
			fallback, _ := fonts[1].font.GlyphIndex(nil, r)
			if main == 0 && fallback == 0 {
				t.Errorf("%v: no glyph for %q (U+%04X)", cm, r, r)
			}
		}
	}
	for i, f := range fonts {
		for fnt, face := range f.sizes {
			cw, _ := cellSize(fnt)
			// Go Mono's advance is a fraction of a dot over the cell, so compare whole dots.
			if adv, ok := face.GlyphAdvance('M'); !ok || adv.Round() != cw {
				t.Errorf("font file %d, font %d: advance %v, want %d dots", i, fnt, adv, cw)
			}
		}
	}
}
