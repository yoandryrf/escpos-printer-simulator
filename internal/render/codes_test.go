package render

import (
	"strings"
	"testing"

	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
)

// rowSpan returns the first and last black x in row y.
func rowSpan(t *testing.T, in string, y int) (int, int) {
	t.Helper()
	img := draw(in)
	first, last := -1, -1
	for x := 0; x < img.Bounds().Dx(); x++ {
		if img.Pix[y*img.Stride+x] == 1 {
			if first < 0 {
				first = x
			}
			last = x
		}
	}
	return first, last
}

func TestEAN13Width(t *testing.T) {
	first, last := rowSpan(t, "\x1dw\x02\x1dh\x28\x1dk\x024006381333931\x00", topMargin+10)
	if last-first+1 != 95*2-2 && last-first+1 != 95*2 {
		t.Fatalf("EAN13 span %d dots, want about 190", last-first+1)
	}
}

func TestBarcodeHRI(t *testing.T) {
	without := draw("\x1dh\x28\x1dk\x04ABC\x00").Bounds().Dy()
	with := draw("\x1dh\x28\x1dH\x02\x1dk\x04ABC\x00").Bounds().Dy()
	if with-without != 24 {
		t.Fatalf("HRI below adds %d dots, want 24", with-without)
	}
}

func TestCode128CodeSetC(t *testing.T) {
	if got := code128Data("{C\x0c\x22\x38{B-x{{"); got != "123456-x{" {
		t.Fatalf("got %q", got)
	}
}

func TestQRDrawn(t *testing.T) {
	img := draw("\x1d(k\x03\x001C\x04\x1d(k\x08\x001P0hello\x1d(k\x03\x001Q0")
	if b := black(img); b == 0 || b%16 != 0 {
		t.Fatalf("QR black dots %d must be a positive multiple of 4x4", b)
	}
}

func TestUnsupportedBarcodeWarns(t *testing.T) {
	_, warnings := Image(escpos.Decode([]byte("\x1dk\x01012345\x00")), 80)
	if len(warnings) != 1 || !strings.Contains(warnings[0], "UPC-E") {
		t.Fatalf("got %v", warnings)
	}
}

func TestRenderTruncatedImage(t *testing.T) {
	img, _ := Image(escpos.Decode([]byte("OK\n\x1dv0\x00\x10\x00\x10\x00\xff")), 80)
	if img.Bounds().Dx() != 576 {
		t.Fatal("bad image")
	}
}

func TestInlineColumnImageStripes(t *testing.T) {
	stripe := "\x1b*\x21\x02\x00\xff\xff\xff\xff\xff\xff\n"
	one := draw("\x1b3\x18" + stripe).Bounds().Dy()
	two := draw("\x1b3\x18" + stripe + stripe).Bounds().Dy()
	if two-one != 24 {
		t.Fatalf("ESC * stripes with 24-dot spacing must touch: diff %d", two-one)
	}
}
