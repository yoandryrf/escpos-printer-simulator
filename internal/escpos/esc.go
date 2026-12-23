package escpos

import (
	"bytes"
	"fmt"
)

// esc decodes ESC commands.
func (d *Decoder) esc(b []byte, final bool) (int, *Op) {
	if len(b) < 2 {
		return 0, nil
	}
	cmd := b[1]
	has := func(k int) bool { return len(b) >= k }
	name := fmt.Sprintf("ESC %s", cmdName(cmd))
	switch cmd {
	case '@':
		d.reset()
		return 2, &Op{Kind: KindInit, Name: "ESC @ initialize", Style: d.style()}
	case '2':
		d.st.LineSpacing = 30
		return 2, d.styleOp("ESC 2 default line spacing")
	case 'i', 'm':
		return 2, &Op{Kind: KindCut, Name: name + " partial cut", Cut: &Cut{Partial: true}}
	case 'v':
		return 2, &Op{Kind: KindStatusQuery, Name: "ESC v paper status", Query: &Query{Kind: "esc_v"}}
	case 'L', 'S', 0x0C:
		return 2, warn(name, "page mode not supported")
	case '!', 'E', 'G', '-', 'M', 'a', '3', 'd', 'J', 't', 'R', '{', ' ', 'e', 'U', 'V', 'r', 'u', '=', 'T', '%', '?':
		if !has(3) {
			return 0, nil
		}
		return 3, d.escArg(cmd, b[2])
	case 'p':
		if !has(5) {
			return 0, nil
		}
		pin := 2
		if b[2] == 1 || b[2] == 49 {
			pin = 5
		}
		return 5, &Op{Kind: KindDrawerKick, Name: fmt.Sprintf("ESC p drawer kick pin %d", pin),
			Kick: &Kick{Pin: pin, OnMs: int(b[3]) * 2, OffMs: int(b[4]) * 2}}
	case 'B':
		if !has(4) {
			return 0, nil
		}
		return 4, &Op{Kind: KindBeep, Name: fmt.Sprintf("ESC B beep x%d", b[2]), Beep: &Beep{Times: int(b[2]), Ms: int(b[3]) * 100}}
	case '$', '\\':
		if !has(4) {
			return 0, nil
		}
		n := le16(b[2], b[3])
		if cmd == '\\' {
			n = int(int16(n))
			return 4, &Op{Kind: KindPosition, Name: fmt.Sprintf("%s %d relative position", name, n), Move: &Move{Relative: true, Dots: n}}
		}
		return 4, &Op{Kind: KindPosition, Name: fmt.Sprintf("%s %d absolute position", name, n), Move: &Move{Dots: n}}
	case 'c':
		if !has(4) {
			return 0, nil
		}
		return 4, warn(name, "panel/sensor setting ignored")
	case 'W':
		if !has(10) {
			return 0, nil
		}
		return 10, warn(name, "page mode not supported")
	case 'D':
		return d.tabs(b, final)
	case '*':
		return d.bitImage(b)
	case '&':
		return d.userChars(b)
	case '(':
		if !has(5) {
			return 0, nil
		}
		total := 5 + le16(b[3], b[4])
		if !has(total) {
			return 0, nil
		}
		if b[2] == 'A' {
			return total, &Op{Kind: KindBeep, Name: "ESC ( A beep", Beep: &Beep{Times: 1}}
		}
		return total, warn(fmt.Sprintf("ESC ( %s", cmdName(b[2])), "not supported")
	default:
		return 2, warn(name, "unknown command")
	}
}

// escArg handles ESC commands with exactly one parameter byte.
func (d *Decoder) escArg(cmd, n byte) *Op {
	name := fmt.Sprintf("ESC %s %d", cmdName(cmd), n)
	switch cmd {
	case '!':
		d.st.Font = int(n & 1)
		d.st.Bold = n&0x08 != 0
		d.st.Height = 1 + int(n>>4&1)
		d.st.Width = 1 + int(n>>5&1)
		d.st.Underline = 0
		if n&0x80 != 0 {
			d.st.Underline = 1
		}
		return d.styleOp(name + " print mode")
	case 'E':
		d.st.Bold = n&1 == 1
		return d.styleOp(name + " bold")
	case 'G':
		d.st.DoubleStrike = n&1 == 1
		return d.styleOp(name + " double-strike")
	case '-':
		u := int(n % 48)
		if u > 2 {
			op := d.styleOp(name + " underline")
			op.Warning = fmt.Sprintf("%s: invalid underline mode", name)
			return op
		}
		d.st.Underline = u
		return d.styleOp(name + " underline")
	case 'M':
		f := int(n % 48)
		if f > 1 {
			f = 1
		}
		d.st.Font = f
		return d.styleOp(name + " font")
	case 'a':
		j := int(n % 48)
		if j > 2 {
			j = 0
		}
		d.st.Justify = j
		return d.styleOp(name + " justification")
	case '3':
		d.st.LineSpacing = int(n)
		return d.styleOp(name + " line spacing")
	case 'd':
		return &Op{Kind: KindFeedLines, Name: name + " feed lines", N: int(n)}
	case 'J':
		return &Op{Kind: KindFeedDots, Name: name + " feed dots", N: int(n)}
	case 't':
		op := d.styleOp(name + " code page")
		if codePages[int(n)] == nil {
			op.Warning = fmt.Sprintf("%s: code page %d not supported, keeping %d", name, n, d.st.CodePage)
			return op
		}
		d.st.CodePage = int(n)
		op.Style = d.style()
		return op
	case 'R':
		op := d.styleOp(name + " international charset")
		if _, ok := intlSets[int(n)]; !ok {
			op.Warning = fmt.Sprintf("%s: charset %d not supported, keeping %d", name, n, d.st.Charset)
			return op
		}
		d.st.Charset = int(n)
		op.Style = d.style()
		return op
	case '{':
		d.st.UpsideDown = n&1 == 1
		return d.styleOp(name + " upside-down")
	case 'e':
		return warn(name, "reverse feed not supported")
	case 'V':
		return warn(name, "90° rotation not supported")
	default:
		return warn(name, "ignored")
	}
}

// tabs decodes ESC D n1..nk NUL (at most 32 positions).
func (d *Decoder) tabs(b []byte, final bool) (int, *Op) {
	end := bytes.IndexByte(b[2:min(len(b), 2+33)], 0)
	if end < 0 {
		if !final && len(b) < 2+33 {
			return 0, nil
		}
		end = min(len(b)-2, 32)
		d.st.Tabs = tabStops(b[2 : 2+end])
		op := d.styleOp("ESC D set tabs")
		op.Warning = "ESC D: missing NUL terminator"
		return 2 + end, op
	}
	d.st.Tabs = tabStops(b[2 : 2+end])
	return 3 + end, d.styleOp("ESC D set tabs")
}

// tabStops keeps strictly increasing positions, as the printer does.
func tabStops(b []byte) []int {
	out := []int{}
	for _, c := range b {
		if len(out) == 0 || int(c) > out[len(out)-1] {
			out = append(out, int(c))
		}
	}
	return out
}

// bitImage decodes ESC * m nL nH d1..dk (column format, printed inline on the current line).
func (d *Decoder) bitImage(b []byte) (int, *Op) {
	if len(b) < 5 {
		return 0, nil
	}
	m, w := b[2], le16(b[3], b[4])
	var rowBytes, sx, sy int
	switch m {
	case 0:
		rowBytes, sx, sy = 1, 2, 3
	case 1:
		rowBytes, sx, sy = 1, 1, 3
	case 32:
		rowBytes, sx, sy = 3, 2, 1
	case 33:
		rowBytes, sx, sy = 3, 1, 1
	default:
		return 5, warn(fmt.Sprintf("ESC * %d", m), "unknown bit image mode")
	}
	k := w * rowBytes
	if len(b) < 5+k {
		return 0, nil
	}
	img := columnImage("ESC *", b[5:5+k], w, rowBytes)
	img.ScaleX, img.ScaleY, img.Inline = sx, sy, true
	return 5 + k, &Op{Kind: KindImage, Name: fmt.Sprintf("ESC * %d bit image %dx%d", m, w, rowBytes*8), Image: img}
}

// userChars skips ESC & y c1 c2 [x d1..d(y*x)]... (user-defined characters are not emulated).
func (d *Decoder) userChars(b []byte) (int, *Op) {
	if len(b) < 5 {
		return 0, nil
	}
	y, c1, c2 := int(b[2]), int(b[3]), int(b[4])
	i := 5
	for c := c1; c <= c2 && c-c1 < 96; c++ {
		if len(b) < i+1 {
			return 0, nil
		}
		i += 1 + int(b[i])*y
	}
	if len(b) < i {
		return 0, nil
	}
	return i, warn("ESC &", "user-defined characters ignored")
}

// cmdName shows a command byte as a character when printable, else as hex.
func cmdName(c byte) string {
	if c > 0x20 && c < 0x7f {
		return string(rune(c))
	}
	return fmt.Sprintf("0x%02X", c)
}
