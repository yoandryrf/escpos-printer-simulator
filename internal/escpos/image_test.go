package escpos

import (
	"strings"
	"testing"
)

// pixels returns the image as rows of '#' and '.'.
func pixels(im *Image) []string {
	rows := make([]string, im.Height)
	for y := 0; y < im.Height; y++ {
		row := make([]byte, im.Width)
		for x := 0; x < im.Width; x++ {
			row[x] = '.'
			if im.At(x, y) {
				row[x] = '#'
			}
		}
		rows[y] = string(row)
	}
	return rows
}

func TestRasterGSv0(t *testing.T) {
	ops := Decode([]byte("\x1dv0\x01\x01\x00\x02\x00\xf0\x0f"))
	im := ops[0].Image
	if ops[0].Kind != KindImage || im.Width != 8 || im.Height != 2 || im.ScaleX != 2 || im.ScaleY != 1 {
		t.Fatalf("got %+v", im)
	}
	if got := pixels(im); got[0] != "####...." || got[1] != "....####" {
		t.Fatalf("got %v", got)
	}
}

func TestColumnESCStar(t *testing.T) {
	ops := Decode([]byte("\x1b*\x00\x02\x00\x80\x01"))
	im := ops[0].Image
	if !im.Inline || im.Width != 2 || im.Height != 8 || im.ScaleX != 2 || im.ScaleY != 3 {
		t.Fatalf("got %+v", im)
	}
	got := pixels(im)
	if got[0] != "#." || got[7] != ".#" || got[3] != ".." {
		t.Fatalf("got %v", got)
	}
	ops = Decode([]byte("\x1b*\x21\x01\x00\x80\x00\x01"))
	if im := ops[0].Image; im.Height != 24 || !im.At(0, 0) || !im.At(0, 23) || im.At(0, 12) {
		t.Fatalf("24-dot got %v", pixels(im))
	}
}

func TestDownloadedImage(t *testing.T) {
	data := []byte("\x1d*\x01\x01\x80\x00\x00\x00\x00\x00\x00\x01\x1d/\x03")
	ops := Decode(data)
	if ops[0].Kind != KindDefineImage || ops[1].Kind != KindImage {
		t.Fatalf("got %v", kinds(ops))
	}
	im := ops[1].Image
	if im.Width != 8 || im.Height != 8 || im.ScaleX != 2 || im.ScaleY != 2 || !im.At(0, 0) || !im.At(7, 7) || im.At(7, 0) {
		t.Fatalf("got %+v %v", im, pixels(im))
	}
	if ops := Decode([]byte("\x1d/\x00")); ops[0].Warning == "" {
		t.Fatal("GS / without GS * must warn")
	}
}

func TestGraphicsGSParenL(t *testing.T) {
	store := []byte{0x1d, '(', 'L', 11, 0, 48, 112, 48, 1, 1, 49, 8, 0, 1, 0, 0xaa}
	print := []byte{0x1d, '(', 'L', 2, 0, 48, 50}
	ops := Decode(append(store, print...))
	if ops[0].Kind != KindDefineImage || ops[1].Kind != KindImage || pixels(ops[1].Image)[0] != "#.#.#.#." {
		t.Fatalf("got %+v", ops)
	}
}

func TestImageSumsDiffer(t *testing.T) {
	a := Decode([]byte("\x1dv0\x00\x01\x00\x01\x00\xf0"))[0].Image.Sum
	b := Decode([]byte("\x1dv0\x00\x01\x00\x01\x00\x0f"))[0].Image.Sum
	if a == b || len(a) != 8 {
		t.Fatalf("sums %q %q", a, b)
	}
}

// Some printing software sends GS * x y with only x*y bytes (row-major, x bytes per row, y rows)
// followed directly by GS /. The standard form needs x*y*8 column-major bytes.
func TestDownloadedImageCompactRowMajor(t *testing.T) {
	ops := Decode([]byte("\x1d*\x01\x02\xf0\x0f\x1d/\x00"))
	if len(ops) != 2 || ops[1].Kind != KindImage {
		t.Fatalf("got %+v", ops)
	}
	im := ops[1].Image
	if im.Width != 8 || im.Height != 2 || pixels(im)[0] != "####...." || pixels(im)[1] != "....####" {
		t.Fatalf("got %+v %v", im, pixels(im))
	}
	if ops[0].Warning != "" || !strings.Contains(ops[0].Name, "row format") {
		t.Fatalf("row format is normal for real printing software: note it in the name, not as a warning: %+v", ops[0])
	}
}

func TestGraphicsScaleClamped(t *testing.T) {
	store := []byte{0x1d, '(', 'L', 11, 0, 48, 112, 48, 64, 255, 49, 8, 0, 1, 0, 0xaa}
	print := []byte{0x1d, '(', 'L', 2, 0, 48, 50}
	im := Decode(append(store, print...))[1].Image
	if im.ScaleX != 2 || im.ScaleY != 2 {
		t.Fatalf("GS ( L scale must be clamped to 1..2, got %dx%d", im.ScaleX, im.ScaleY)
	}
}
