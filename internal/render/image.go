package render

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"strings"

	"github.com/boombuler/barcode"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
)

var palette = color.Palette{color.White, color.Black}

const (
	topMargin    = 8
	bottomMargin = 24
	// maxPaperDots caps the rendered paper length (about 5 m at 203 dpi) so garbage input
	// cannot allocate gigabytes; longer jobs are cut with a render warning.
	maxPaperDots = 40000
	// maxOverprint caps the dots drawn by line items, in times the longest paper. Without moving back
	// a job cannot pass 1; moving back it could draw on one line forever.
	maxOverprint = 2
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
	x    int // left edge from the margin, set when placed on a line
	draw func(c *canvas, x, y int)
}

type imageRenderer struct {
	c        *canvas
	dots     int
	y        int
	st       escpos.Style
	line     []item
	pos      int  // print position in dots from the left margin
	lineEnd  int  // right edge of the items on the line
	area     area // print area of the current line, valid while pending
	badMove  bool // a move outside the print area was already reported
	justify  int
	upside   bool
	pending  bool
	drawn    int             // dots covered by line items so far
	qrKey    string          // level and data of qrCode
	qrCode   barcode.Barcode // last QR drawn: a big one is slow to encode and a job can repeat it
	full     bool            // the maxOverprint budget is spent; nothing more is drawn
	warnings []string
}

// Image renders ops as a 1-bit receipt at the real dot width of widthMM paper (1 px = 1 dot).
// It returns warnings for elements it could not draw.
func Image(ops []escpos.Op, widthMM int) (*image.Paletted, []string) {
	dots := Dots(widthMM)
	r := &imageRenderer{c: newCanvas(dots), dots: dots, y: topMargin, st: escpos.DefaultStyle()}
	for _, op := range ops {
		if r.y >= maxPaperDots || r.full {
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
	case escpos.KindPosition:
		r.move(op.Move)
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
	case escpos.KindMissingLogo:
		r.endLine()
		r.label("["+strings.ToUpper(op.Text)+" NOT STORED]", 0)
	case escpos.KindBarcode:
		r.endLine()
		r.barcode(op.Barcode)
	case escpos.KindQR:
		r.endLine()
		r.qr(op.QR)
	case escpos.KindPDF417:
		r.endLine()
		r.pdf417(op.PDF417)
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
	if !r.pending && endsLine(op.Kind) {
		r.pos = 0
	}
}

// printArea returns the area of the current line, or of the next one if nothing is pending.
func (r *imageRenderer) printArea() area {
	if r.pending {
		return r.area
	}
	return areaOf(r.st, r.dots)
}

// move changes the print position; one outside the print area is ignored, as the printer does.
func (r *imageRenderer) move(m *escpos.Move) {
	x, ok := r.printArea().target(m, r.pos)
	if ok {
		r.pos = x
		return
	}
	if !r.badMove {
		r.badMove = true
		r.warnings = append(r.warnings, "print position outside the print area ignored")
	}
}

// add places an item on the current line, wrapping first if it does not fit.
func (r *imageRenderer) add(it item) {
	if r.full {
		return
	}
	if r.drawn += it.w * it.h; r.drawn > maxOverprint*maxPaperDots*r.dots {
		r.full = true
		r.warnings = append(r.warnings, "receipt truncated: too much overprinting")
		return
	}
	if (r.pending || r.pos > 0) && r.pos+it.w > r.printArea().width {
		r.flush()
	}
	if !r.pending {
		r.area = r.printArea()
		r.pending, r.justify, r.upside = true, r.st.Justify, r.st.UpsideDown
	}
	it.x = r.pos
	r.line = append(r.line, it)
	r.pos += it.w
	r.lineEnd = max(r.lineEnd, r.pos)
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
		r.pos = 0
		return
	}
	h := 0
	for _, it := range r.line {
		h = max(h, it.h)
	}
	x0 := startX(r.area, r.justify, r.lineEnd)
	for _, it := range r.line {
		x := it.x
		if r.upside {
			x = r.lineEnd - it.x - it.w
		}
		it.draw(r.c, x0+x, r.y+h-it.h)
	}
	r.y += max(h, r.st.LineSpacing)
	r.line, r.lineEnd, r.pos, r.pending = nil, 0, 0, false
}

// startX returns the left edge in a of an element w dots wide for justification j.
func startX(a area, j, w int) int {
	switch j {
	case 1:
		return a.left + max(0, (a.width-w)/2)
	case 2:
		return a.left + max(0, a.width-w)
	}
	return a.left
}

// blockX returns the left edge of a block w dots wide printed in st; left-justified it starts at the print position.
func (r *imageRenderer) blockX(st escpos.Style, w int) int {
	x := startX(areaOf(st, r.dots), st.Justify, w)
	if st.Justify == 0 {
		x += r.pos
	}
	return x
}

// block prints it on its own rows with the justification and margins of st.
func (r *imageRenderer) block(it item, st escpos.Style) {
	it.draw(r.c, r.blockX(st, it.w), r.y)
	r.y += it.h
}

// tab adds spaces up to the next tab stop (default every 8 columns).
func (r *imageRenderer) tab() {
	cw, _ := cellSize(r.st.Font)
	col := r.pos / cw
	stops := r.st.Tabs
	if stops == nil {
		for c := 8; c < r.printArea().width/cw; c += 8 {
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
	}}, st)
}

// image draws a bitmap inline (ESC *) or as its own block (other sources).
func (r *imageRenderer) image(im *escpos.Image) {
	sx, sy := max(1, im.ScaleX), max(1, im.ScaleY)
	w, h := im.Width*sx, im.Height*sy
	if !im.Inline {
		r.endLine()
	}
	if w > r.dots {
		r.warnings = append(r.warnings, fmt.Sprintf("%s image is %d dots wide, paper is %d", im.Source, w, r.dots))
	} else if x := r.blockX(r.st, w); !im.Inline && x+w > r.dots {
		r.warnings = append(r.warnings, fmt.Sprintf("%s image is %d dots wide and starts at dot %d, paper is %d", im.Source, w, x, r.dots))
	}
	it := item{w: w, h: h, draw: func(c *canvas, x0, y0 int) {
		visible := min(w, r.dots-x0) // an image can be far wider than the paper
		for y := 0; y < h && y0+y < maxPaperDots; y++ {
			for x := 0; x < visible; x++ {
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
	r.block(it, r.st)
	r.pos = 0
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
