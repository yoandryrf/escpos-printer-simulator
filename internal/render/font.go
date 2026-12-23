package render

import (
	_ "embed"
	"image"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

// fontTTF is JetBrains Mono (SIL Open Font License, see fonts/OFL.txt).
//
//go:embed fonts/JetBrainsMono-Medium.ttf
var fontTTF []byte

type glyphKey struct {
	font int
	r    rune
}

// fontFace is one font loaded at the font A and font B sizes.
type fontFace struct {
	font  *opentype.Font
	sizes [2]font.Face
}

var (
	fontOnce sync.Once
	// fonts are tried in order: Go Mono only draws the few code page symbols JetBrains Mono lacks (₧ ⌐ ⌠ ⌡ ⁿ ‗).
	fonts   [2]fontFace
	glyphMu sync.Mutex
	glyphs  = map[glyphKey][]bool{}
)

// loadFonts parses the fonts at sizes whose advance is 12 dots (font A) and 9 dots (font B).
// The fonts are embedded, so a parse error is a programming error.
func loadFonts() {
	for i, ttf := range [][]byte{fontTTF, gomono.TTF} {
		f, err := opentype.Parse(ttf)
		if err != nil {
			panic(err)
		}
		fonts[i].font = f
		for j, size := range []float64{20, 15} {
			if fonts[i].sizes[j], err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone}); err != nil {
				panic(err)
			}
		}
	}
}

// faceFor returns the face of the first font that has r, or the main font's if none does.
func faceFor(fnt int, r rune) font.Face {
	for _, f := range fonts {
		if g, err := f.font.GlyphIndex(nil, r); err == nil && g != 0 {
			return f.sizes[fnt]
		}
	}
	return fonts[0].sizes[fnt]
}

// glyph returns the 1-bit cell bitmap (row-major, cellSize(fnt)) of r, cached.
func glyph(fnt int, r rune) []bool {
	fontOnce.Do(loadFonts)
	glyphMu.Lock()
	defer glyphMu.Unlock()
	k := glyphKey{fnt, r}
	if g, ok := glyphs[k]; ok {
		return g
	}
	cw, ch := cellSize(fnt)
	baseline := 19
	if fnt == 1 {
		baseline = 13
	}
	dst := image.NewAlpha(image.Rect(0, 0, cw, ch))
	d := font.Drawer{Dst: dst, Src: image.Opaque, Face: faceFor(fnt, r), Dot: fixed.P(0, baseline)}
	d.DrawString(string(r))
	g := make([]bool, cw*ch)
	for i, a := range dst.Pix {
		g[i] = a >= 0x80
	}
	glyphs[k] = g
	return g
}
