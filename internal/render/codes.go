package render

import (
	"fmt"
	"image/color"
	"strings"

	"github.com/boombuler/barcode"
	"github.com/boombuler/barcode/codabar"
	"github.com/boombuler/barcode/code128"
	"github.com/boombuler/barcode/code39"
	"github.com/boombuler/barcode/code93"
	"github.com/boombuler/barcode/ean"
	"github.com/boombuler/barcode/qr"
	"github.com/boombuler/barcode/twooffive"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/pdf417"
)

var qrLevels = map[string]qr.ErrorCorrectionLevel{"L": qr.L, "M": qr.M, "Q": qr.Q, "H": qr.H}

// isBlack reports whether a barcode module color is dark.
func isBlack(c color.Color) bool {
	r, _, _, _ := c.RGBA()
	return r < 0x8000
}

// encodeBarcode builds the module pattern and the human-readable text for b.
func encodeBarcode(b *escpos.Barcode) (barcode.Barcode, string, error) {
	data := b.Data
	var bc barcode.Barcode
	var err error
	switch b.Type {
	case "UPC-A":
		bc, err = ean.Encode("0" + data)
	case "EAN13", "EAN8":
		bc, err = ean.Encode(data)
	case "CODE39":
		data = strings.Trim(data, "*")
		bc, err = code39.Encode(data, false, false)
	case "ITF":
		bc, err = twooffive.Encode(data, true)
	case "CODABAR":
		bc, err = codabar.Encode(data)
	case "CODE93":
		bc, err = code93.Encode(data, true, false)
	case "CODE128":
		data = code128Data(data)
		bc, err = code128.Encode(data)
		data = strings.Map(func(r rune) rune {
			if r >= code128.FNC1 && r <= code128.FNC4 {
				return -1
			}
			return r
		}, data)
	default:
		err = fmt.Errorf("%s is not supported by the renderer", b.Type)
	}
	return bc, data, err
}

// code128Data converts ESC/POS CODE128 data ("{A"/"{B"/"{C" code-set prefixes, "{1".."{4" FNC,
// "{{" literal, and code set C bytes 0..99) to plain text for the encoder, which picks code sets itself.
func code128Data(s string) string {
	var sb strings.Builder
	set := byte('B')
	for i := 0; i < len(s); i++ {
		if s[i] == '{' && i+1 < len(s) {
			i++
			switch s[i] {
			case 'A', 'B', 'C':
				set = s[i]
			case '1':
				sb.WriteRune(code128.FNC1)
			case '2':
				sb.WriteRune(code128.FNC2)
			case '3':
				sb.WriteRune(code128.FNC3)
			case '4':
				sb.WriteRune(code128.FNC4)
			case '{':
				sb.WriteByte('{')
			}
			continue
		}
		if set == 'C' {
			fmt.Fprintf(&sb, "%02d", s[i])
			continue
		}
		sb.WriteByte(s[i])
	}
	return sb.String()
}

// barcode draws a 1D barcode with its HRI text above and/or below.
func (r *imageRenderer) barcode(b *escpos.Barcode) {
	bc, text, err := encodeBarcode(b)
	if err != nil {
		r.warnings = append(r.warnings, fmt.Sprintf("barcode %s %q: %v", b.Type, b.Data, err))
		r.label(fmt.Sprintf("[BARCODE %s %s]", b.Type, b.Data), 1)
		return
	}
	if b.HRIPos == 1 || b.HRIPos == 3 {
		r.label(text, b.HRIFont)
	}
	mw, h := max(1, b.ModuleWidth), max(1, b.Height)
	modules := bc.Bounds().Dx()
	origin := bc.Bounds().Min
	r.block(item{w: modules * mw, h: h, draw: func(c *canvas, x0, y0 int) {
		for m := 0; m < modules; m++ {
			if !isBlack(bc.At(origin.X+m, origin.Y)) {
				continue
			}
			for x := 0; x < mw; x++ {
				for y := 0; y < h; y++ {
					c.set(x0+m*mw+x, y0+y, true)
				}
			}
		}
	}}, r.st)
	if b.HRIPos == 2 || b.HRIPos == 3 {
		r.label(text, b.HRIFont)
	}
}

// label prints one line of text in font fnt with the current justification.
func (r *imageRenderer) label(s string, fnt int) {
	st := escpos.DefaultStyle()
	st.Font, st.Justify = fnt, r.st.Justify
	st.MarginLeft, st.PrintWidth = r.st.MarginLeft, r.st.PrintWidth
	r.textBlock(s, st)
}

// qr draws a QR symbol with Size dots per module.
func (r *imageRenderer) qr(q *escpos.QR) {
	if r.y >= maxPaperDots {
		return // past the end of the paper: a job can hold thousands of these
	}
	key := q.EC + q.Data
	code, err := r.qrCode, error(nil)
	if code == nil || key != r.qrKey {
		code, err = qr.Encode(q.Data, qrLevels[q.EC], qr.Auto)
		r.qrKey, r.qrCode = key, code
	}
	if err != nil {
		r.warnings = append(r.warnings, fmt.Sprintf("QR %q: %v", q.Data, err))
		r.label("[QR]", 1)
		return
	}
	if q.Model != 2 {
		r.warnings = append(r.warnings, fmt.Sprintf("QR model %d drawn as model 2", q.Model))
	}
	n, s := code.Bounds().Dx(), max(1, q.Size)
	origin := code.Bounds().Min
	r.block(item{w: n * s, h: n * s, draw: func(c *canvas, x0, y0 int) {
		for my := 0; my < n; my++ {
			for mx := 0; mx < n; mx++ {
				if !isBlack(code.At(origin.X+mx, origin.Y+my)) {
					continue
				}
				for y := 0; y < s; y++ {
					for x := 0; x < s; x++ {
						c.set(x0+mx*s+x, y0+my*s+y, true)
					}
				}
			}
		}
	}}, r.st)
}

// pdf417 draws a PDF417 symbol, or a label if it does not fit, which a printer leaves blank.
func (r *imageRenderer) pdf417(p *escpos.PDF417) {
	if r.y >= maxPaperDots {
		return // past the end of the paper: a job can hold thousands of these
	}
	columns := 0
	for area := r.printArea().width / p.Width; pdf417.Width(columns+1) <= area; {
		columns++
	}
	rows, err := pdf417.Encode(p.Data, pdf417.Options{Columns: p.Columns, Rows: p.Rows, MaxColumns: columns, Level: p.Level, Ratio: p.Ratio})
	if err != nil {
		r.warnings = append(r.warnings, fmt.Sprintf("PDF417 not printed: %v", err))
		r.label("[PDF417]", 1)
		return
	}
	w, h := len(rows[0])*p.Width, p.RowHeight*p.Width
	r.block(item{w: w, h: len(rows) * h, draw: func(c *canvas, x0, y0 int) {
		for y := 0; y < len(rows)*h; y++ {
			for x := 0; x < w; x++ {
				if rows[y/h][x/p.Width] {
					c.set(x0+x, y0+y, true)
				}
			}
		}
	}}, r.st)
}
