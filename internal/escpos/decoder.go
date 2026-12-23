package escpos

import (
	"encoding/hex"
	"fmt"
)

// maxTextRun is the longest text op; longer runs are split so a run without a line feed
// is not scanned again on every Feed.
const maxTextRun = 4096

// maxPrintedData caps the QR and PDF417 data that the print ops of one job carry. A few bytes print the stored
// data again, so without it a small job could grow to gigabytes.
const maxPrintedData = 1 << 20

// Decoder turns a byte stream into Ops incrementally. Feed may be called with arbitrary chunks;
// commands split across chunks are completed on the next Feed. Not safe for concurrent use.
type Decoder struct {
	buf        []byte
	off        int
	st         Style
	qr         QR
	pdf417     PDF417
	printed    int // bytes of QR and PDF417 data in print ops so far
	downloaded *Image
	graphics   *Image
	logos      Logos           // non-volatile memory
	logoBytes  int             // size of logos
	ownLogos   map[string]bool // logos stored by this data; nil if it changed none
	usedLogos  Logos
	midLine    bool // something was placed on the current line
}

// NewDecoder returns a decoder in power-on state.
func NewDecoder() *Decoder {
	d := &Decoder{logos: Logos{}}
	d.reset()
	return d
}

// Decode decodes a complete job.
func Decode(data []byte) []Op {
	d := NewDecoder()
	return append(d.Feed(data), d.Close()...)
}

// reset restores power-on state (ESC @). Downloaded images survive, matching lenient printers.
func (d *Decoder) reset() {
	d.st = DefaultStyle()
	d.qr = QR{Model: 2, Size: 3, EC: "L"}
	d.pdf417 = PDF417{Width: 3, RowHeight: 3, Ratio: 1}
}

// Feed appends p and returns every op that is now complete.
func (d *Decoder) Feed(p []byte) []Op {
	d.buf = append(d.buf, p...)
	return d.run(false)
}

// Close flushes pending text and reports a command left incomplete at end of job.
func (d *Decoder) Close() []Op { return d.run(true) }

// run decodes as much of d.buf as possible. With final, incomplete data becomes a warning op.
func (d *Decoder) run(final bool) []Op {
	var ops []Op
	i := 0
	for i < len(d.buf) {
		n, op := d.safeStep(d.buf[i:], final)
		if n == 0 {
			if final {
				rest := d.buf[i:]
				ops = append(ops, d.finish(Op{Kind: KindUnknown, Name: "truncated command",
					Warning: fmt.Sprintf("job ended inside a command (%d bytes left)", len(rest))}, rest, i))
				i = len(d.buf)
			}
			break
		}
		if op != nil {
			d.trackLine(op)
			ops = append(ops, d.finish(*op, d.buf[i:i+n], i))
		}
		i += n
	}
	if i > 0 {
		d.off += i
		d.buf = append(d.buf[:0:0], d.buf[i:]...)
	}
	return ops
}

// trackLine updates midLine after op.
func (d *Decoder) trackLine(op *Op) {
	switch op.Kind {
	case KindText, KindTab:
		d.midLine = true
	case KindPosition:
		d.midLine = d.midLine || op.Move.Dots != 0
	case KindImage:
		d.midLine = op.Image.Inline
	case KindInit, KindLF, KindFeedLines, KindFeedDots, KindCut, KindBarcode, KindQR, KindPDF417, KindMissingLogo, KindDrawerKick, KindBeep:
		d.midLine = false
	}
}

// finish sets position fields of op from its raw bytes.
func (d *Decoder) finish(op Op, raw []byte, i int) Op {
	op.Offset = d.off + i
	op.Len = len(raw)
	if len(raw) > 32 {
		op.Hex = hex.EncodeToString(raw[:32]) + "…"
	} else {
		op.Hex = hex.EncodeToString(raw)
	}
	return op
}

// safeStep runs step and converts a panic into a 1-byte warning op, so bad input never crashes a job.
func (d *Decoder) safeStep(b []byte, final bool) (n int, op *Op) {
	defer func() {
		if r := recover(); r != nil {
			n, op = 1, &Op{Kind: KindUnknown, Name: "decoder error", Warning: fmt.Sprintf("internal decoder error: %v", r)}
		}
	}()
	return d.step(b, final)
}

// step decodes one command or text run at b[0]. It returns n == 0 when more bytes are needed,
// and a nil op for bytes that are consumed silently.
func (d *Decoder) step(b []byte, final bool) (int, *Op) {
	switch c := b[0]; {
	case c == 0x00 || c == 0x0D:
		return 1, nil
	case c == 0x0A:
		return 1, &Op{Kind: KindLF, Name: "LF"}
	case c == 0x09:
		return 1, &Op{Kind: KindTab, Name: "HT"}
	case c == 0x1B:
		return d.esc(b, final)
	case c == 0x1D:
		return d.gs(b, final)
	case c == 0x10:
		return d.dle(b)
	case c == 0x1C:
		return d.fs(b)
	case c < 0x20:
		return 1, warn(fmt.Sprintf("0x%02X", c), "unsupported control byte")
	default:
		return d.text(b, final)
	}
}

// text consumes a run of printable bytes, at most maxTextRun. The run waits for a terminator
// unless final or full, so chunked and whole decoding give identical ops.
func (d *Decoder) text(b []byte, final bool) (int, *Op) {
	j := 0
	for j < len(b) && j < maxTextRun && b[j] >= 0x20 {
		j++
	}
	if j == len(b) && j < maxTextRun && !final {
		return 0, nil
	}
	return j, &Op{Kind: KindText, Name: "text", Text: decodeText(b[:j], d.st.CodePage, d.st.Charset), Style: d.style()}
}

// style returns a copy of the current style.
func (d *Decoder) style() *Style {
	s := d.st
	if d.st.Tabs != nil {
		s.Tabs = append([]int{}, d.st.Tabs...)
	}
	return &s
}

// styleOp returns a style op carrying the current style.
func (d *Decoder) styleOp(name string) *Op { return &Op{Kind: KindStyle, Name: name, Style: d.style()} }

// warn returns an unknown op with a warning.
func warn(name, msg string) *Op {
	return &Op{Kind: KindUnknown, Name: name, Warning: name + ": " + msg}
}
