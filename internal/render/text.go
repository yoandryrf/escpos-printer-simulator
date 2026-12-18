// Package render draws decoded ESC/POS ops as plain text or as a 1-bit receipt image.
package render

import (
	"fmt"
	"strings"

	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
)

// Dots returns the printable width in dots for a paper width in mm (58 → 384, otherwise 576).
func Dots(widthMM int) int {
	if widthMM == 58 {
		return 384
	}
	return 576
}

// cellSize returns the character cell of font 0 (A, 12×24) or 1 (B, 9×17).
func cellSize(font int) (w, h int) {
	if font == 1 {
		return 9, 17
	}
	return 12, 24
}

// maxTextLines caps the plain-text render, like maxPaperDots caps the image, so a few bytes of
// paper feed commands cannot build millions of empty lines.
const maxTextLines = 2000

// Text renders ops as plain text: one line per printed line, padded for justification,
// with bracketed markers for images, codes, events and cuts. Past maxTextLines it stops
// and ends with a "---- TRUNCATED ----" line.
func Text(ops []escpos.Op, widthMM int) string {
	t := &textRenderer{maxDots: Dots(widthMM), st: escpos.DefaultStyle()}
	for _, op := range ops {
		if t.truncated {
			break
		}
		t.op(op)
	}
	if t.pending && !t.truncated {
		t.flush()
	}
	if t.truncated {
		t.lines = append(t.lines, "---- TRUNCATED ----")
	}
	if len(t.lines) == 0 {
		return ""
	}
	return strings.Join(t.lines, "\n") + "\n"
}

type textRenderer struct {
	maxDots   int
	st        escpos.Style
	lines     []string
	cur       []rune
	dots      int
	justify   int
	pending   bool
	truncated bool
}

// op applies one op.
func (t *textRenderer) op(op escpos.Op) {
	if op.Style != nil {
		t.st = *op.Style
	}
	switch op.Kind {
	case escpos.KindText:
		for _, r := range op.Text {
			t.char(r)
		}
	case escpos.KindLF:
		t.flush()
	case escpos.KindTab:
		t.tab()
	case escpos.KindFeedLines:
		n := op.N
		if t.pending {
			t.flush()
			n--
		}
		t.blank(n)
	case escpos.KindFeedDots:
		if t.pending {
			t.flush()
		}
		if t.st.LineSpacing > 0 {
			t.blank(op.N / t.st.LineSpacing)
		}
	case escpos.KindCut:
		t.marker("---- CUT ----")
		if op.Cut.Partial {
			t.lines[len(t.lines)-1] = "---- PARTIAL CUT ----"
		}
	case escpos.KindImage:
		im := op.Image
		t.marker(fmt.Sprintf("[IMAGE %dx%d]", im.Width*im.ScaleX, im.Height*im.ScaleY))
	case escpos.KindBarcode:
		t.marker(fmt.Sprintf("[BARCODE %s %q]", op.Barcode.Type, op.Barcode.Data))
	case escpos.KindQR:
		t.marker(fmt.Sprintf("[QR %q]", op.QR.Data))
	case escpos.KindDrawerKick:
		t.marker(fmt.Sprintf("[DRAWER KICK pin %d]", op.Kick.Pin))
	case escpos.KindBeep:
		t.marker(fmt.Sprintf("[BEEP x%d]", op.Beep.Times))
	}
}

// char adds one character, wrapping when the line is full.
func (t *textRenderer) char(r rune) {
	cw, _ := cellSize(t.st.Font)
	w := cw * t.st.Width
	if t.pending && t.dots+w > t.maxDots {
		t.flush()
	}
	if !t.pending {
		t.pending, t.justify = true, t.st.Justify
	}
	t.cur = append(t.cur, r)
	t.dots += w
}

// tab pads with spaces to the next tab stop (default every 8 columns).
func (t *textRenderer) tab() {
	cw, _ := cellSize(t.st.Font)
	col := t.dots / cw
	stops := t.st.Tabs
	if stops == nil {
		for c := 8; c < t.maxDots/cw; c += 8 {
			stops = append(stops, c)
		}
	}
	for _, s := range stops {
		if s > col {
			for i := col; i < s; i++ {
				t.char(' ')
			}
			return
		}
	}
}

// flush ends the current line (an empty line if nothing is pending).
func (t *textRenderer) flush() {
	line := string(t.cur)
	free := (t.maxDots - t.dots) / 12
	switch t.justify {
	case 1:
		line = strings.Repeat(" ", free/2) + line
	case 2:
		line = strings.Repeat(" ", free) + line
	}
	if !t.pending {
		line = ""
	}
	t.add(line)
	t.cur, t.dots, t.pending = nil, 0, false
}

// blank adds n empty lines.
func (t *textRenderer) blank(n int) {
	for ; n > 0 && !t.truncated; n-- {
		t.add("")
	}
}

// add appends one line, or marks the render truncated once maxTextLines lines exist.
func (t *textRenderer) add(line string) {
	if len(t.lines) >= maxTextLines {
		t.truncated = true
		return
	}
	t.lines = append(t.lines, line)
}

// marker ends any pending line and adds s on its own line, justified like text.
func (t *textRenderer) marker(s string) {
	if t.pending {
		t.flush()
	}
	free := t.maxDots/12 - len([]rune(s))
	switch {
	case free > 0 && t.st.Justify == 1:
		s = strings.Repeat(" ", free/2) + s
	case free > 0 && t.st.Justify == 2:
		s = strings.Repeat(" ", free) + s
	}
	t.add(s)
}
