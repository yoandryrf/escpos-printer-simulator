// Package render draws decoded ESC/POS ops as plain text or as a 1-bit receipt image.
package render

import (
	"fmt"
	"sort"
	"strings"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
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

// area is the printable part of the paper, in dots.
type area struct{ left, width int }

// areaOf returns the print area of st on paper dots wide, always inside the paper and at least one
// font A character wide.
func areaOf(st escpos.Style, dots int) area {
	a := area{left: min(st.MarginLeft, dots-12)}
	a.width = dots - a.left
	if st.PrintWidth > 0 {
		a.width = min(a.width, max(st.PrintWidth, 12))
	}
	return a
}

// target returns the position m leads to from pos, and false if it falls outside the area.
func (a area) target(m *escpos.Move, pos int) (int, bool) {
	x := m.Dots
	if m.Relative {
		x += pos
	}
	return x, x >= 0 && x < a.width
}

// endsLine reports whether an op of kind k leaves the print position at the start of a line.
func endsLine(k escpos.Kind) bool {
	switch k {
	case escpos.KindInit, escpos.KindFeedLines, escpos.KindFeedDots, escpos.KindCut, escpos.KindBarcode,
		escpos.KindQR, escpos.KindPDF417, escpos.KindMissingLogo, escpos.KindDrawerKick, escpos.KindBeep:
		return true
	}
	return false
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
	cur       []rune // current line, from the left margin
	starts    []int  // dot where each rune of cur starts
	next      int    // index in cur of the next rune
	pos       int    // print position in dots from the left margin
	dots      int    // right edge of the content of the line
	area      area   // print area of the current line, valid while pending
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
	case escpos.KindPosition:
		t.move(op.Move)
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
		t.block(fmt.Sprintf("[IMAGE %dx%d]", im.Width*im.ScaleX, im.Height*im.ScaleY))
	case escpos.KindMissingLogo:
		t.block("[" + strings.ToUpper(op.Text) + " NOT STORED]")
	case escpos.KindBarcode:
		t.block(fmt.Sprintf("[BARCODE %s %q]", op.Barcode.Type, op.Barcode.Data))
	case escpos.KindQR:
		t.block(fmt.Sprintf("[QR %q]", op.QR.Data))
	case escpos.KindPDF417:
		t.block(fmt.Sprintf("[PDF417 %q]", op.PDF417.Data))
	case escpos.KindDrawerKick:
		t.marker(fmt.Sprintf("[DRAWER KICK pin %d]", op.Kick.Pin))
	case escpos.KindBeep:
		t.marker(fmt.Sprintf("[BEEP x%d]", op.Beep.Times))
	}
	if !t.pending && endsLine(op.Kind) {
		t.newLine()
	}
}

// newLine forgets the current line.
func (t *textRenderer) newLine() {
	t.cur, t.starts, t.next, t.pos, t.dots, t.pending = nil, nil, 0, 0, 0, false
}

// printArea returns the area of the current line, or of the next one if nothing is pending.
func (t *textRenderer) printArea() area {
	if t.pending {
		return t.area
	}
	return areaOf(t.st, t.maxDots)
}

// move changes the print position. Forward it pads with spaces to the 12-dot column of the target, at
// least one after text; backward the next characters replace the ones there.
func (t *textRenderer) move(m *escpos.Move) {
	x, ok := t.printArea().target(m, t.pos)
	if !ok {
		return
	}
	if x > t.dots {
		pad := x/12 - len(t.cur)
		if len(t.cur) > 0 {
			pad = max(pad, 1)
		}
		for i := 0; i < pad; i++ {
			t.cur, t.starts = append(t.cur, ' '), append(t.starts, min(t.dots+i*12, x))
		}
		t.pos, t.dots, t.next = x, x, len(t.cur)
		return
	}
	t.pos, t.next = x, sort.SearchInts(t.starts, x)
}

// char adds one character, wrapping when the line is full.
func (t *textRenderer) char(r rune) {
	cw, _ := cellSize(t.st.Font)
	w := cw * t.st.Width
	if (t.pending || t.pos > 0) && t.pos+w > t.printArea().width {
		t.flush()
	}
	if !t.pending {
		t.area = t.printArea()
		t.pending, t.justify = true, t.st.Justify
	}
	if t.next == len(t.cur) {
		t.cur, t.starts = append(t.cur, r), append(t.starts, t.pos)
	} else if r != ' ' && (r != '_' || t.cur[t.next] == ' ') { // underlining by overprinting keeps the word
		t.cur[t.next] = r
	}
	t.next++
	t.pos += w
	t.dots = max(t.dots, t.pos)
}

// tab pads with spaces to the next tab stop (default every 8 columns).
func (t *textRenderer) tab() {
	cw, _ := cellSize(t.st.Font)
	col := t.pos / cw
	stops := t.st.Tabs
	if stops == nil {
		for c := 8; c < t.printArea().width/cw; c += 8 {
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
	a := t.printArea()
	free := max(0, a.width-t.dots) / 12
	switch t.justify {
	case 1:
		line = strings.Repeat(" ", free/2) + line
	case 2:
		line = strings.Repeat(" ", free) + line
	}
	line = strings.Repeat(" ", a.left/12) + line
	if !t.pending {
		line = ""
	}
	t.add(line)
	t.newLine()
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

// marker ends any pending line and adds s on its own line, justified like text on the whole paper.
func (t *textRenderer) marker(s string) {
	if t.pending {
		t.flush()
	}
	t.justified(s, area{width: t.maxDots}, 0)
}

// block ends any pending line and adds s on its own line inside the print area.
func (t *textRenderer) block(s string) {
	if t.pending {
		t.flush()
	}
	t.justified(s, areaOf(t.st, t.maxDots), t.pos)
	t.newLine()
}

// justified adds s justified in a; left-justified it starts at pos dots.
func (t *textRenderer) justified(s string, a area, pos int) {
	pad := pos / 12
	free := max(0, a.width/12-len([]rune(s)))
	switch t.st.Justify {
	case 1:
		pad = free / 2
	case 2:
		pad = free
	}
	t.add(strings.Repeat(" ", a.left/12+pad) + s)
}
