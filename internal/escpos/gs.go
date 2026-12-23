package escpos

import (
	"bytes"
	"fmt"
	"strings"
)

var barcodeTypes = map[byte]string{
	0: "UPC-A", 1: "UPC-E", 2: "EAN13", 3: "EAN8", 4: "CODE39", 5: "ITF", 6: "CODABAR",
	65: "UPC-A", 66: "UPC-E", 67: "EAN13", 68: "EAN8", 69: "CODE39", 70: "ITF", 71: "CODABAR", 72: "CODE93", 73: "CODE128",
}

var ecLevels = map[byte]string{48: "L", 49: "M", 50: "Q", 51: "H"}

// gs decodes GS commands.
func (d *Decoder) gs(b []byte, final bool) (int, *Op) {
	if len(b) < 2 {
		return 0, nil
	}
	cmd := b[1]
	has := func(k int) bool { return len(b) >= k }
	name := fmt.Sprintf("GS %s", cmdName(cmd))
	switch cmd {
	case '!', 'B', 'h', 'w', 'H', 'f', 'a', 'I', 'r', 'b', 'T':
		if !has(3) {
			return 0, nil
		}
		return 3, d.gsArg(cmd, b[2])
	case 'V':
		if !has(3) {
			return 0, nil
		}
		switch m := b[2]; m {
		case 0, 48:
			return 3, &Op{Kind: KindCut, Name: "GS V full cut", Cut: &Cut{}}
		case 1, 49:
			return 3, &Op{Kind: KindCut, Name: "GS V partial cut", Cut: &Cut{Partial: true}}
		case 65, 66, 97, 98, 103, 104:
			if !has(4) {
				return 0, nil
			}
			partial := m%2 == 0
			return 4, &Op{Kind: KindCut, Name: fmt.Sprintf("GS V %d feed and cut", m), Cut: &Cut{Partial: partial, FeedDots: int(b[3])}}
		default:
			return 3, warn(fmt.Sprintf("GS V %d", m), "unknown cut mode")
		}
	case 'k':
		return d.barcode(b, final)
	case '*':
		if !has(4) {
			return 0, nil
		}
		x, y := int(b[2]), int(b[3])
		if compact := 4 + x*y; has(compact+2) && b[compact] == 0x1D && b[compact+1] == '/' {
			d.downloaded = rowImage("GS *", b[4:compact], x*8, y)
			return compact, &Op{Kind: KindDefineImage, Name: fmt.Sprintf("GS * define image %dx%d (row format)", x*8, y)}
		}
		k := x * y * 8
		if !has(4 + k) {
			return 0, nil
		}
		d.downloaded = columnImage("GS *", b[4:4+k], x*8, y)
		return 4 + k, &Op{Kind: KindDefineImage, Name: fmt.Sprintf("GS * define image %dx%d", x*8, y*8)}
	case '/':
		if !has(3) {
			return 0, nil
		}
		if d.downloaded == nil {
			return 3, warn("GS /", "no downloaded image defined")
		}
		img := *d.downloaded
		img.Source = "GS /"
		img.ScaleX, img.ScaleY = 1+int(b[2]&1), 1+int(b[2]>>1&1)
		return 3, &Op{Kind: KindImage, Name: fmt.Sprintf("GS / %d print downloaded image", b[2]), Image: &img, Style: d.style()}
	case 'v':
		if !has(3) {
			return 0, nil
		}
		if b[2] != '0' {
			return 2, warn(name, "unknown command")
		}
		if !has(8) {
			return 0, nil
		}
		m, xb, h := b[3], le16(b[4], b[5]), le16(b[6], b[7])
		k := xb * h
		if k > maxImageBytes {
			return 8, warn("GS v 0", "raster image too large")
		}
		if !has(8 + k) {
			return 0, nil
		}
		img := rowImage("GS v 0", b[8:8+k], xb*8, h)
		img.ScaleX, img.ScaleY = 1+int(m&1), 1+int(m>>1&1)
		return 8 + k, &Op{Kind: KindImage, Name: fmt.Sprintf("GS v 0 raster image %dx%d", xb*8, h), Image: img, Style: d.style()}
	case '(':
		if !has(5) {
			return 0, nil
		}
		total := 5 + le16(b[3], b[4])
		if !has(total) {
			return 0, nil
		}
		switch b[2] {
		case 'k':
			return total, d.qrCmd(b[5:total])
		case 'L':
			return total, d.graphicsCmd(b[5:total])
		default:
			return total, warn(fmt.Sprintf("GS ( %s", cmdName(b[2])), "not supported")
		}
	case '8':
		if !has(7) {
			return 0, nil
		}
		total := 7 + (int(b[3]) | int(b[4])<<8 | int(b[5])<<16 | int(b[6])<<24)
		if total > maxImageBytes+64 {
			return 7, warn("GS 8 L", "graphics too large")
		}
		if !has(total) {
			return 0, nil
		}
		if b[2] != 'L' {
			return total, warn("GS 8 "+cmdName(b[2]), "not supported")
		}
		op := d.graphicsCmd(b[7:total])
		op.Name = strings.Replace(op.Name, "GS ( L", "GS 8 L", 1)
		op.Warning = strings.Replace(op.Warning, "GS ( L", "GS 8 L", 1)
		return total, op
	case 'L', 'W':
		if !has(4) {
			return 0, nil
		}
		return 4, d.margin(cmd, le16(b[2], b[3]))
	case 'P', '$', '\\':
		if !has(4) {
			return 0, nil
		}
		return 4, warn(name, "layout command not supported")
	default:
		return 2, warn(name, "unknown command")
	}
}

// margin handles GS L (left margin) and GS W (print area width), which only work at the start of a line.
func (d *Decoder) margin(cmd byte, n int) *Op {
	name := fmt.Sprintf("GS %c %d", cmd, n)
	label := " left margin"
	if cmd == 'W' {
		label = " print area width"
	}
	if d.midLine {
		op := d.styleOp(name + label)
		op.Warning = name + ": ignored, not at the start of a line"
		return op
	}
	if cmd == 'W' {
		d.st.PrintWidth = n
	} else {
		d.st.MarginLeft = n
	}
	return d.styleOp(name + label)
}

// gsArg handles GS commands with exactly one parameter byte.
func (d *Decoder) gsArg(cmd, n byte) *Op {
	name := fmt.Sprintf("GS %s %d", cmdName(cmd), n)
	switch cmd {
	case '!':
		d.st.Width = int(n>>4&7) + 1
		d.st.Height = int(n&7) + 1
		return d.styleOp(name + " character size")
	case 'B':
		d.st.Reverse = n&1 == 1
		return d.styleOp(name + " reverse")
	case 'h':
		d.st.BarcodeHeight = max(1, int(n))
		return d.styleOp(name + " barcode height")
	case 'w':
		if n < 1 || n > 6 {
			op := d.styleOp(name + " barcode width")
			op.Warning = name + ": module width must be 1..6"
			return op
		}
		d.st.BarcodeWidth = int(n)
		return d.styleOp(name + " barcode width")
	case 'H':
		d.st.HRIPos = int(n%48) & 3
		return d.styleOp(name + " HRI position")
	case 'f':
		d.st.HRIFont = int(n%48) & 1
		return d.styleOp(name + " HRI font")
	case 'a':
		return &Op{Kind: KindASB, Name: name + " automatic status back", N: int(n)}
	case 'I':
		return &Op{Kind: KindStatusQuery, Name: name + " printer ID", Query: &Query{Kind: "gs_i", N: int(n)}}
	case 'r':
		return &Op{Kind: KindStatusQuery, Name: name + " status", Query: &Query{Kind: "gs_r", N: int(n)}}
	default:
		return warn(name, "ignored")
	}
}

// barcode decodes GS k in form A (m 0..6, NUL-terminated) and form B (m 65..73, length byte).
func (d *Decoder) barcode(b []byte, final bool) (int, *Op) {
	if len(b) < 3 {
		return 0, nil
	}
	m := b[2]
	typ, ok := barcodeTypes[m]
	if !ok {
		return 3, warn(fmt.Sprintf("GS k %d", m), "unknown barcode type")
	}
	var data []byte
	var n int
	if m <= 6 {
		end := bytes.IndexByte(b[3:min(len(b), 3+256)], 0)
		if end < 0 {
			if !final && len(b) < 3+256 {
				return 0, nil
			}
			return 3, warn("GS k", "barcode data without NUL terminator")
		}
		data, n = b[3:3+end], 4+end
	} else {
		if len(b) < 4 {
			return 0, nil
		}
		l := int(b[3])
		if len(b) < 4+l {
			return 0, nil
		}
		data, n = b[4:4+l], 4+l
	}
	return n, &Op{Kind: KindBarcode, Name: "GS k " + typ, Style: d.style(), Barcode: &Barcode{
		Type: typ, Data: string(data), Height: d.st.BarcodeHeight, ModuleWidth: d.st.BarcodeWidth,
		HRIPos: d.st.HRIPos, HRIFont: d.st.HRIFont}}
}

// qrCmd handles GS ( k with p = cn fn params...; cn 48 is PDF417 and cn 49 is QR; others are not emulated.
func (d *Decoder) qrCmd(p []byte) *Op {
	if len(p) < 2 {
		return warn("GS ( k", "missing cn/fn")
	}
	cn, fn := p[0], p[1]
	if cn == 48 {
		return d.pdf417Cmd(p)
	}
	if cn != 49 {
		return warn(fmt.Sprintf("GS ( k cn=%d", cn), "only PDF417 (cn=48) and QR (cn=49) are supported")
	}
	arg := byte(0)
	if len(p) > 2 {
		arg = p[2]
	}
	switch fn {
	case 65:
		d.qr.Model = int(arg) - 48
		return &Op{Kind: KindConfig, Name: fmt.Sprintf("GS ( k QR model %d", d.qr.Model)}
	case 67:
		d.qr.Size = min(max(int(arg), 1), 16)
		return &Op{Kind: KindConfig, Name: fmt.Sprintf("GS ( k QR module size %d", d.qr.Size)}
	case 69:
		if ec, ok := ecLevels[arg]; ok {
			d.qr.EC = ec
		}
		return &Op{Kind: KindConfig, Name: "GS ( k QR error level " + d.qr.EC}
	case 80:
		d.qr.Data = ""
		if len(p) > 3 {
			d.qr.Data = string(p[3:])
		}
		return &Op{Kind: KindConfig, Name: fmt.Sprintf("GS ( k QR store %d bytes", len(d.qr.Data))}
	case 81:
		if d.qr.Data == "" {
			return warn("GS ( k print QR", "no QR data stored")
		}
		if d.printed += len(d.qr.Data); d.printed > maxPrintedData {
			return warn("GS ( k print QR", "too much QR and PDF417 data in one job")
		}
		q := d.qr
		return &Op{Kind: KindQR, Name: "GS ( k print QR", QR: &q, Style: d.style()}
	default:
		return warn(fmt.Sprintf("GS ( k fn=%d", fn), "not supported")
	}
}

// pdf417Cmd handles the PDF417 functions of GS ( k. Like a printer, it ignores values out of range.
func (d *Decoder) pdf417Cmd(p []byte) *Op {
	fn := p[1]
	s := &d.pdf417
	config := func(name string, v int) *Op {
		return &Op{Kind: KindConfig, Name: fmt.Sprintf("GS ( k PDF417 %s %d", name, v)}
	}
	switch fn {
	case 80:
		s.Data = ""
		if len(p) > 3 {
			s.Data = string(p[3:])
		}
		return &Op{Kind: KindConfig, Name: fmt.Sprintf("GS ( k PDF417 store %d bytes", len(s.Data))}
	case 81:
		if s.Data == "" {
			return warn("GS ( k print PDF417", "no PDF417 data stored")
		}
		if d.printed += len(s.Data); d.printed > maxPrintedData {
			return warn("GS ( k print PDF417", "too much QR and PDF417 data in one job")
		}
		symbol := *s
		return &Op{Kind: KindPDF417, Name: "GS ( k print PDF417", PDF417: &symbol, Style: d.style()}
	}
	arg := -1
	if len(p) > 2 {
		arg = int(p[2])
	}
	switch {
	case fn == 65 && arg >= 0 && arg <= 30:
		s.Columns = arg
		return config("columns", arg)
	case fn == 66 && (arg == 0 || arg >= 3 && arg <= 90):
		s.Rows = arg
		return config("rows", arg)
	case fn == 67 && arg >= 2 && arg <= 8:
		s.Width = arg
		return config("module width", arg)
	case fn == 68 && arg >= 2 && arg <= 8:
		s.RowHeight = arg
		return config("row height", arg)
	case fn == 69 && arg == 48 && len(p) > 3 && p[3] >= 48 && p[3] <= 56:
		s.Level, s.Ratio = int(p[3])-48, 0
		return config("error level", s.Level)
	case fn == 69 && arg == 49 && len(p) > 3 && p[3] >= 1 && p[3] <= 40:
		s.Ratio = int(p[3])
		return config("error ratio", s.Ratio)
	case fn == 70 && arg == 0:
		return config("options", 0)
	case fn == 70 && arg == 1:
		return warn("GS ( k PDF417 options 1", "truncated PDF417 is not supported, the full symbol is printed")
	case fn >= 65 && fn <= 70:
		return warn(fmt.Sprintf("GS ( k PDF417 fn=%d", fn), "value out of range")
	}
	return warn(fmt.Sprintf("GS ( k PDF417 fn=%d", fn), "not supported")
}

// graphicsCmd handles GS ( L with p = m fn params...; fn 112 stores, fn 2/50 prints,
// fn 65-69 handle logos.
func (d *Decoder) graphicsCmd(p []byte) *Op {
	if len(p) < 2 {
		return warn("GS ( L", "missing m/fn")
	}
	switch p[1] {
	case 65, 66, 67, 69:
		return d.gsLogo(p)
	case 112:
		if len(p) < 10 {
			return warn("GS ( L fn=112", "header too short")
		}
		w, h := le16(p[6], p[7]), le16(p[8], p[9])
		need := (w + 7) / 8 * h
		if len(p)-10 < need {
			return warn("GS ( L fn=112", "graphics data shorter than declared")
		}
		img := rowImage("GS ( L", p[10:10+need], w, h)
		img.ScaleX, img.ScaleY = min(max(1, int(p[3])), 2), min(max(1, int(p[4])), 2)
		d.graphics = img
		return &Op{Kind: KindDefineImage, Name: fmt.Sprintf("GS ( L store graphics %dx%d", w, h)}
	case 2, 50:
		if d.graphics == nil {
			return warn("GS ( L print", "no graphics stored")
		}
		img := *d.graphics
		return &Op{Kind: KindImage, Name: "GS ( L print graphics", Image: &img, Style: d.style()}
	default:
		return warn(fmt.Sprintf("GS ( L fn=%d", p[1]), "not supported")
	}
}
