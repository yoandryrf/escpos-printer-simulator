package render

import (
	"image"
	"sync"

	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"
)

type glyphKey struct {
	font int
	r    rune
}

var (
	fontOnce sync.Once
	faces    [2]font.Face
	glyphMu  sync.Mutex
	glyphs   = map[glyphKey][]bool{}
)

// loadFaces parses Go Mono at sizes whose advance is 12 dots (font A) and 9 dots (font B).
// The font is embedded, so a parse error is a programming error.
func loadFaces() {
	f, err := opentype.Parse(gomono.TTF)
	if err != nil {
		panic(err)
	}
	for i, size := range []float64{20, 15} {
		if faces[i], err = opentype.NewFace(f, &opentype.FaceOptions{Size: size, DPI: 72, Hinting: font.HintingNone}); err != nil {
			panic(err)
		}
	}
}

// glyph returns the 1-bit cell bitmap (row-major, cellSize(fnt)) of r, cached.
func glyph(fnt int, r rune) []bool {
	fontOnce.Do(loadFaces)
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
	d := font.Drawer{Dst: dst, Src: image.Opaque, Face: faces[fnt], Dot: fixed.P(0, baseline)}
	d.DrawString(string(r))
	g := make([]bool, cw*ch)
	for i, a := range dst.Pix {
		g[i] = a >= 0x80
	}
	glyphs[k] = g
	return g
}
