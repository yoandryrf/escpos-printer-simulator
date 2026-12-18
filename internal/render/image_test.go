package render

import (
	"image"
	"strings"
	"testing"

	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
)

// draw renders a raw ESC/POS string on 80 mm paper.
func draw(in string) *image.Paletted {
	img, _ := Image(escpos.Decode([]byte(in)), 80)
	return img
}

// black counts black dots.
func black(img *image.Paletted) int {
	n := 0
	for _, v := range img.Pix {
		if v == 1 {
			n++
		}
	}
	return n
}

// minX returns the leftmost black column, or -1.
func minX(img *image.Paletted) int {
	b := img.Bounds()
	for x := 0; x < b.Dx(); x++ {
		for y := 0; y < b.Dy(); y++ {
			if img.Pix[y*img.Stride+x] == 1 {
				return x
			}
		}
	}
	return -1
}

func TestImageWidthAndLineAdvance(t *testing.T) {
	if w := draw("Hi\n").Bounds().Dx(); w != 576 {
		t.Fatalf("80mm width %d", w)
	}
	img58, _ := Image(escpos.Decode([]byte("Hi\n")), 58)
	if img58.Bounds().Dx() != 384 {
		t.Fatal("58mm width")
	}
	one, two := draw("A\n").Bounds().Dy(), draw("A\nB\n").Bounds().Dy()
	if two-one != 30 {
		t.Fatalf("line advance %d, want 30", two-one)
	}
	if h := draw("\x1d!\x11A\n").Bounds().Dy(); h-one != 18 {
		t.Fatalf("double-height line advance %d, want 48", h-one+30)
	}
}

func TestStyles(t *testing.T) {
	normal := black(draw("MMMM\n"))
	if normal == 0 {
		t.Fatal("no glyph pixels")
	}
	if b := black(draw("\x1bE\x01MMMM\n")); b <= normal {
		t.Fatalf("bold %d <= normal %d", b, normal)
	}
	if b := black(draw("\x1dB\x01    \n")); b != 4*12*24 {
		t.Fatalf("reverse spaces %d, want %d", b, 4*12*24)
	}
	if b := black(draw("\x1b-\x02  \n")); b != 2*12*2 {
		t.Fatalf("underline %d, want 48", b)
	}
	if b := black(draw("\x1b{\x01MMMM\n")); b != normal {
		t.Fatalf("upside-down changes pixel count: %d vs %d", b, normal)
	}
}

func TestJustification(t *testing.T) {
	if x := minX(draw("\x1ba\x01I\n")); x < 270 || x > 290 {
		t.Fatalf("centered I at x=%d", x)
	}
	if x := minX(draw("\x1ba\x02I\n")); x < 564 {
		t.Fatalf("right I at x=%d", x)
	}
	if x := minX(draw("I\n")); x > 12 {
		t.Fatalf("left I at x=%d", x)
	}
}

func TestWrapsAtPaperWidth(t *testing.T) {
	one := draw("A\n").Bounds().Dy()
	if h := draw(string(make([]byte, 0)) + "AAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n").Bounds().Dy(); h-one != 30 {
		t.Fatalf("49 chars must wrap to 2 lines, height diff %d", h-one)
	}
}

func TestPNG(t *testing.T) {
	b, _, err := PNG(escpos.Decode([]byte("Hi\n")), 80)
	if err != nil || len(b) < 8 || string(b[1:4]) != "PNG" {
		t.Fatalf("bad png: %v", err)
	}
}

func TestRenderLengthCapped(t *testing.T) {
	data := []byte{}
	for i := 0; i < 4000; i++ {
		data = append(data, 0x1b, 'J', 255)
	}
	img, warnings := Image(escpos.Decode(append(data, "end\n"...)), 80)
	if h := img.Bounds().Dy(); h > maxPaperDots+bottomMargin {
		t.Fatalf("height %d exceeds cap %d", h, maxPaperDots)
	}
	if len(warnings) == 0 || !strings.Contains(warnings[len(warnings)-1], "truncated") {
		t.Fatalf("want a truncation warning, got %v", warnings)
	}
}
