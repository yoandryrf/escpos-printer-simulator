package render

import (
	"strings"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
)

// blackSpan returns the first and last black columns of in on widthMM paper, and the render warnings.
func blackSpan(in string, widthMM int) (int, int, []string) {
	img, warnings := Image(escpos.Decode([]byte(in)), widthMM)
	first, last := -1, -1
	for x := 0; x < img.Rect.Dx(); x++ {
		for y := 0; y < img.Rect.Dy(); y++ {
			if img.Pix[y*img.Stride+x] == 1 {
				if first < 0 {
					first = x
				}
				last = x
			}
		}
	}
	return first, last, warnings
}

// box is a reversed space: a solid black cell of 12 dots, so its edges are exact.
const box = "\x1dB\x01 \x1dB\x00"

// bar is an 8x1 black raster image.
const bar = "\x1dv0\x00\x01\x00\x01\x00\xff"

func TestPositionInImage(t *testing.T) {
	for name, c := range map[string]struct {
		in          string
		mm          int
		first, last int
	}{
		"absolute":                {"\x1b$\x90\x01" + box + "\n", 80, 400, 411},
		"absolute 58 mm":          {"\x1b$\x2c\x01" + box + "\n", 58, 300, 311},
		"relative":                {"\x1b$\x64\x00\x1b\\\x05\x00" + box + "\n", 80, 105, 116},
		"back overprints":         {"\x1b$\x64\x00" + box + "\x1b\\\xf4\xff" + box + "\n", 80, 100, 111},
		"ends with the line":      {"\x1b$\x64\x00\n" + box + "\n", 80, 0, 11},
		"margin":                  {"\x1dL\x18\x00" + box + "\n", 80, 24, 35},
		"absolute from margin":    {"\x1dL\x18\x00\x1b$\x64\x00" + box + "\n", 80, 124, 135},
		"right in area":           {"\x1dL\x18\x00\x1dW\x2c\x01\x1ba\x02" + box + "\n", 80, 312, 323},
		"center in area":          {"\x1dL\x18\x00\x1dW\x2c\x01\x1ba\x01" + box + "\n", 80, 168, 179},
		"width beyond the paper":  {"\x1dL\x18\x00\x1dW\xff\xff\x1ba\x02" + box + "\n", 80, 564, 575},
		"margin beyond the paper": {"\x1dL\xff\xff" + box + "\n", 80, 564, 575},
		"image at position":       {"\x1b$\x64\x00" + bar, 80, 100, 107},
		"image right in area":     {"\x1dL\x18\x00\x1dW\x2c\x01\x1ba\x02" + bar, 80, 316, 323},
	} {
		if first, last, w := blackSpan(c.in, c.mm); first != c.first || last != c.last || len(w) != 0 {
			t.Errorf("%s: black dots %d..%d, warnings %v; want %d..%d", name, first, last, w, c.first, c.last)
		}
	}
}

func TestPositionOutsideAreaIgnored(t *testing.T) {
	in := box + "\x1b$\x58\x02\x1b\\\x9c\xff" + box + "\n"
	if first, last, w := blackSpan(in, 80); first != 0 || last != 23 || len(w) != 1 {
		t.Fatalf("black dots %d..%d, warnings %v", first, last, w)
	}
}

func TestPrintWidthWraps(t *testing.T) {
	if got := text("\x1dL\x18\x00\x1dW\x30\x00abcdef\n", 80); got != "  abcd\n  ef\n" {
		t.Errorf("text %q", got)
	}
	one, two := draw("abcd\n").Bounds().Dy(), draw("\x1dW\x30\x00abcdef\n").Bounds().Dy()
	if two-one != 30 {
		t.Errorf("image grew %d dots, want one more line (30)", two-one)
	}
}

func TestPositionInText(t *testing.T) {
	for name, c := range map[string]struct{ in, want string }{
		"columns":              {"Tea\x1b$\x78\x003.50\nCroissant\x1b$\x78\x002.20\n", "Tea       3.50\nCroissant 2.20\n"},
		"double width":         {"\x1d!\x10TOT\x1d!\x00\x1b$\x78\x003.50\n", "TOT       3.50\n"},
		"never glued":          {"abcd\x1b\\\x03\x00ef\n", "abcd ef\n"},
		"small move back":      {"abcd\x1b\\\xfd\xffef\n", "abcdef\n"},
		"back overprints":      {"abc\x1b$\x00\x00X\n", "Xbc\n"},
		"space keeps text":     {"abc\x1b$\x00\x00 Y\n", "aYc\n"},
		"underline keeps text": {"abc\x1b$\x00\x00___\n", "abc\n"},
		"margin":               {"\x1dL\x18\x00ab\n", "  ab\n"},
		"position, no text":    {"\x1b$\x78\x00\nab\n", "\nab\n"},
		"QR at position":       {"\x1d(k\x04\x001P0x\x1b$\x18\x00\x1d(k\x03\x001Q0", "  [QR \"x\"]\n"},
		"outside the area":     {"ab\x1b$\xff\xffcd\n", "abcd\n"},
	} {
		if got := text(c.in, 80); got != c.want {
			t.Errorf("%s: got %q want %q", name, got, c.want)
		}
	}
}

func TestManyBadPositionsWarnOnce(t *testing.T) {
	_, _, w := blackSpan(strings.Repeat("\x1b$\xff\xff", 1000), 80)
	if len(w) != 1 {
		t.Fatalf("%d warnings, want 1", len(w))
	}
}

func TestImagePushedOffThePaperWarns(t *testing.T) {
	if _, last, w := blackSpan("\x1b$\x3b\x02"+bar, 80); last != 575 || len(w) != 1 {
		t.Fatalf("last black dot %d, warnings %v", last, w)
	}
}

// overprinted returns a job at the 50,000 command limit that prints 8x text over the same line.
func overprinted() []escpos.Op {
	return escpos.Decode([]byte("\x1d!\x77" + strings.Repeat("\x1b$\x00\x00MMMMMM", 25000)))
}

func TestOverprintingIsCapped(t *testing.T) {
	start := time.Now()
	_, warnings := Image(overprinted(), 80)
	t.Logf("rendered in %v", time.Since(start))
	if len(warnings) != 1 || !strings.Contains(warnings[0], "overprinting") {
		t.Fatalf("want one overprinting warning, got %v", warnings)
	}
}

func TestWideImagesAreFast(t *testing.T) {
	// A 1 MB logo 65536 dots wide, of which the paper shows 576, printed many times with few bytes.
	job := append([]byte("\x1cq\x01\x00\x20\x10\x00"), make([]byte, 0x2000*0x10*8)...)
	ops := escpos.Decode(append(job, strings.Repeat("\x1cp\x01\x03", 300)...))
	start := time.Now()
	Image(ops, 80)
	t.Logf("rendered in %v", time.Since(start))
	if e := time.Since(start); e > 2*time.Second {
		t.Fatalf("took %v", e)
	}
}

func TestManyPDF417AreFast(t *testing.T) {
	job := "\x1d(k\x0a\x07" + "0P0" + strings.Repeat("Receipt", 257)[:1799] + "\x1d(k\x03\x000C\x02" + strings.Repeat("\x1d(k\x03\x000Q0", 49000)
	for name, in := range map[string]string{"too big": job, "printed": strings.Replace(job, strings.Repeat("Receipt", 100), "", 1)} {
		ops := escpos.Decode([]byte(in))
		start := time.Now()
		Image(ops, 80)
		e := time.Since(start)
		t.Logf("%s: rendered in %v", name, e)
		if e > 2*time.Second {
			t.Errorf("%s: took %v", name, e)
		}
	}
}

// repeatedSymbol returns a job of about 120 KB that stores 60 KB of data and prints it 7000 times, for the
// GS ( k code type cn.
func repeatedSymbol(cn string) []escpos.Op {
	k := func(s string) string {
		n := len(s) + 1
		return "\x1d(k" + string([]byte{byte(n), byte(n >> 8)}) + cn + s
	}
	return escpos.Decode([]byte(k("P0"+strings.Repeat("\x01", 60000)) + strings.Repeat(k("Q0"), 7000)))
}

func TestRepeatedSymbolDataIsLimited(t *testing.T) {
	for name, cn := range map[string]string{"PDF417": "0", "QR": "1"} {
		ops := repeatedSymbol(cn)
		size := 0
		for _, op := range ops {
			if op.PDF417 != nil {
				size += len(op.PDF417.Data)
			}
			if op.QR != nil {
				size += len(op.QR.Data)
			}
		}
		text := len(Text(ops, 80))
		t.Logf("%s: %d bytes in ops, %d of text", name, size, text)
		if size == 0 || size > 2<<20 || text > 8<<20 {
			t.Errorf("%s: a small job must not grow this much", name)
		}
		if ops[len(ops)-1].Warning == "" {
			t.Errorf("%s: symbols past the limit must warn", name)
		}
	}
}

func TestManyQRAreFast(t *testing.T) {
	job := "\x1d(k\xd3\x07" + "1P0" + strings.Repeat("q", 2000) + "\x1d(k\x03\x001C\x01" + strings.Repeat("\x1d(k\x03\x001Q0", 49000)
	small := strings.Replace(job, "\xd3\x07"+"1P0"+strings.Repeat("q", 2000), "\x17\x00"+"1P0"+strings.Repeat("q", 20), 1)
	for name, in := range map[string]string{"big": job, "small": small} {
		ops := escpos.Decode([]byte(in))
		start := time.Now()
		Image(ops, 80)
		e := time.Since(start)
		t.Logf("%s: rendered in %v", name, e)
		if e > 2*time.Second {
			t.Errorf("%s: took %v", name, e)
		}
	}
}
