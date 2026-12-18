package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"

	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
)

var palette = color.Palette{color.White, color.Black}

const (
	topMargin    = 8
	bottomMargin = 24
	// maxPaperDots caps the rendered paper length (about 5 m at 203 dpi) so garbage input
	// cannot allocate gigabytes; longer jobs are cut with a render warning.
	maxPaperDots = 40000
)

// canvas is a white, 1-bit, downward-growing paper strip.
type canvas struct {
	img *image.Paletted
	w   int
}

// newCanvas returns an empty strip w dots wide.
func newCanvas(w int) *canvas {
	return &canvas{img: image.NewPaletted(image.Rect(0, 0, w, 1024), palette), w: w}
}

// set paints dot (x, y) black (on) or white, growing the strip as needed; dots outside the width are dropped.
func (c *canvas) set(x, y int, on bool) {
	if x < 0 || x >= c.w || y < 0 || y >= maxPaperDots {
		return
	}
	if y >= c.img.Rect.Dy() {
		n := image.NewPaletted(image.Rect(0, 0, c.w, max(y+1, c.img.Rect.Dy()*2)), palette)
		copy(n.Pix, c.img.Pix)
		c.img = n
	}
	var v uint8
	if on {
		v = 1
	}
	c.img.Pix[y*c.img.Stride+x] = v
}

// crop returns a copy of the first h rows.
func (c *canvas) crop(h int) *image.Paletted {
	out := image.NewPaletted(image.Rect(0, 0, c.w, h), palette)
	copy(out.Pix, c.img.Pix[:min(len(c.img.Pix), len(out.Pix))])
	return out
}

// item is one element placed on a text line (a glyph or an inline image); y is its top.
type item struct {
	w, h int
	draw func(c *canvas, x, y int)
}

type imageRenderer struct {
	c        *canvas
	dots     int
	y        int
	st       escpos.Style
	line     []item
	lineDots int
	justify  int
	upside   bool
	pending  bool
	warnings []string
}

// Image renders ops as a 1-bit receipt at the real dot width of widthMM paper (1 px = 1 dot).
// It returns warnings for elements it could not draw.
func Image(ops []escpos.Op, widthMM int) (*image.Paletted, []string) {
	dots := Dots(widthMM)
	r := &imageRenderer{c: newCanvas(dots), dots: dots, y: topMargin, st: escpos.DefaultStyle()}
	for _, op := range ops {
		if r.y >= maxPaperDots {
			break
		}
		r.op(op)
	}
	r.endLine()
	if r.y >= maxPaperDots {
		r.y = maxPaperDots
		r.warnings = append(r.warnings, fmt.Sprintf("receipt truncated at %d dots", maxPaperDots))
	}
	return r.c.crop(r.y + bottomMargin), r.warnings
}

// PNG renders ops with Image and encodes the result.
func PNG(ops []escpos.Op, widthMM int) ([]byte, []string, error) {
	img, warnings := Image(ops, widthMM)
	var buf bytes.Buffer
	err := png.Encode(&buf, img)
	return buf.Bytes(), warnings, err
}

// op applies one op.
func (r *imageRenderer) op(op escpos.Op) {
	if op.Style != nil {
		r.st = *op.Style
	}
	switch op.Kind {
	case escpos.KindText:
		for _, ru := range op.Text {
			r.add(glyphItem(ru, r.st))
		}
	case escpos.KindLF:
		r.flush()
	case escpos.KindTab:
		r.tab()
	case escpos.KindFeedLines:
		n := op.N
		if r.pending {
			r.flush()
			n--
		}
		if n > 0 {
			r.y += n * r.st.LineSpacing
		}
	case escpos.KindFeedDots:
		r.endLine()
		r.y += op.N
	case escpos.KindImage:
		r.image(op.Image)
	case escpos.KindBarcode:
		r.endLine()
		r.barcode(op.Barcode)
	case escpos.KindQR:
		r.endLine()
		r.qr(op.QR)
	case escpos.KindCut:
		r.endLine()
		r.cut(op.Cut)
	case escpos.KindDrawerKick:
		r.endLine()
		r.badge(fmt.Sprintf(" DRAWER KICK pin %d ", op.Kick.Pin))
	case escpos.KindBeep:
		r.endLine()
		r.badge(fmt.Sprintf(" BEEP x%d ", op.Beep.Times))
	}
}

// add places an item on the current line, wrapping first if it does not fit.
func (r *imageRenderer) add(it item) {
	if r.pending && r.lineDots+it.w > r.dots {
		r.flush()
	}
	if !r.pending {
		r.pending, r.justify, r.upside = true, r.st.Justify, r.st.UpsideDown
	}
	r.line = append(r.line, it)
	r.lineDots += it.w
}

// endLine flushes the current line only if it has content.
func (r *imageRenderer) endLine() {
	if r.pending {
		r.flush()
	}
}

// flush prints the current line bottom-aligned and advances by max(line height, line spacing).
// An empty line advances by the line spacing.
func (r *imageRenderer) flush() {
	if !r.pending {
		r.y += r.st.LineSpacing
		return
	}
	h := 0
	for _, it := range r.line {
		h = max(h, it.h)
	}
	items := r.line
	if r.upside {
		items = make([]item, len(r.line))
		for i, it := range r.line {
			items[len(r.line)-1-i] = it
		}
	}
	x := r.startX(r.justify, r.lineDots)
	for _, it := range items {
		it.draw(r.c, x, r.y+h-it.h)
		x += it.w
	}
	r.y += max(h, r.st.LineSpacing)
	r.line, r.lineDots, r.pending = nil, 0, false
}

// startX returns the left edge of an element w dots wide for justification j.
func (r *imageRenderer) startX(j, w int) int {
	switch j {
	case 1:
		return max(0, (r.dots-w)/2)
	case 2:
		return max(0, r.dots-w)
	}
	return 0
}

// block prints it on its own rows at the current position.
func (r *imageRenderer) block(it item, justify int) {
	it.draw(r.c, r.startX(justify, it.w), r.y)
	r.y += it.h
}

// tab adds spaces up to the next tab stop (default every 8 columns).
func (r *imageRenderer) tab() {
	cw, _ := cellSize(r.st.Font)
	col := r.lineDots / cw
	stops := r.st.Tabs
	if stops == nil {
		for c := 8; c < r.dots/cw; c += 8 {
			stops = append(stops, c)
		}
	}
	for _, s := range stops {
		if s > col {
			for i := col; i < s; i++ {
				r.add(glyphItem(' ', r.st))
			}
			return
		}
	}
}

// glyphItem draws rune ru with the style's font, size, bold, underline, reverse and rotation.
func glyphItem(ru rune, st escpos.Style) item {
	cw, ch := cellSize(st.Font)
	mask := glyph(st.Font, ru)
	sw, sh := max(1, st.Width), max(1, st.Height)
	w, h := cw*sw, ch*sh
	bold := st.Bold || st.DoubleStrike
	return item{w: w, h: h, draw: func(c *canvas, x0, y0 int) {
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				sx, sy := x/sw, y/sh
				if st.UpsideDown {
					sx, sy = cw-1-sx, ch-1-sy
				}
				on := mask[sy*cw+sx] || bold && sx > 0 && mask[sy*cw+sx-1]
				if st.Underline > 0 && y >= h-st.Underline {
					on = true
				}
				if st.Reverse {
					on = !on
				}
				if on {
					c.set(x0+x, y0+y, true)
				}
			}
		}
	}}
}

// textBlock prints s as one unwrapped line in style st on its own rows.
func (r *imageRenderer) textBlock(s string, st escpos.Style) {
	cw, ch := cellSize(st.Font)
	runes := []rune(s)
	r.block(item{w: len(runes) * cw, h: ch, draw: func(c *canvas, x0, y0 int) {
		for i, ru := range runes {
			glyphItem(ru, st).draw(c, x0+i*cw, y0)
		}
	}}, st.Justify)
}

// image draws a bitmap inline (ESC *) or as its own block (other sources).
func (r *imageRenderer) image(im *escpos.Image) {
	sx, sy := max(1, im.ScaleX), max(1, im.ScaleY)
	w, h := im.Width*sx, im.Height*sy
	if w > r.dots {
		r.warnings = append(r.warnings, fmt.Sprintf("%s image is %d dots wide, paper is %d", im.Source, w, r.dots))
	}
	it := item{w: w, h: h, draw: func(c *canvas, x0, y0 int) {
		for y := 0; y < h && y0+y < maxPaperDots; y++ {
			for x := 0; x < w; x++ {
				if im.At(x/sx, y/sy) {
					c.set(x0+x, y0+y, true)
				}
			}
		}
	}}
	if im.Inline {
		r.add(it)
		return
	}
	r.endLine()
	r.block(it, r.st.Justify)
}

// cut feeds, then draws a dashed line with a centered CUT / PARTIAL CUT label.
func (r *imageRenderer) cut(c *escpos.Cut) {
	r.y += c.FeedDots + 6
	label := " CUT "
	if c.Partial {
		label = " PARTIAL CUT "
	}
	cw, ch := cellSize(1)
	for x := 0; x < r.dots; x++ {
		if x%12 < 8 {
			r.c.set(x, r.y+ch/2, true)
		}
	}
	w := len(label) * cw
	x0 := (r.dots - w) / 2
	for y := 0; y < ch; y++ {
		for x := 0; x < w; x++ {
			r.c.set(x0+x, r.y+y, false)
		}
	}
	st := escpos.DefaultStyle()
	st.Font = 1
	for i, ru := range label {
		glyphItem(ru, st).draw(r.c, x0+i*cw, r.y)
	}
	r.y += ch + 6
}

// badge prints an event marker as centered reversed font-B text.
func (r *imageRenderer) badge(s string) {
	st := escpos.DefaultStyle()
	st.Font, st.Reverse, st.Justify = 1, true, 1
	r.y += 4
	r.textBlock(s, st)
	r.y += 4
}
