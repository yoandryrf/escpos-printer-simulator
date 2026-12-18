package render

import (
	"strings"
	"testing"

	"printersim/internal/escpos"
)

func text(in string, mm int) string { return Text(escpos.Decode([]byte(in)), mm) }

func TestTextBasics(t *testing.T) {
	got := text("\x1b@Left\n\x1ba\x01Mid\n\x1ba\x02Right\n", 58)
	want := "Left\n" + strings.Repeat(" ", 14) + "Mid\n" + strings.Repeat(" ", 27) + "Right\n"
	if got != want {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}

func TestTextWrapAndDoubleWidth(t *testing.T) {
	got := text(strings.Repeat("a", 50)+"\n\x1d!\x10"+strings.Repeat("b", 30)+"\n", 80)
	lines := strings.Split(strings.TrimRight(got, "\n"), "\n")
	if len(lines) != 4 || len(lines[0]) != 48 || lines[1] != "aa" || len(lines[2]) != 24 || len(lines[3]) != 6 {
		t.Fatalf("got %q", lines)
	}
}

func TestTextFeedsAndMarkers(t *testing.T) {
	in := "A\x1bd\x03B\n\x1dk\x04AB\x00\x1d(k\x05\x001P0xy\x1d(k\x03\x001Q0\x1dv0\x00\x01\x00\x02\x00\x00\x00\x1bp\x00\x01\x01\x1bB\x02\x01\x1dV\x01"
	got := text(in, 80)
	for _, want := range []string{"A\n\n\nB\n", `[BARCODE CODE39 "AB"]`, `[QR "xy"]`, "[IMAGE 8x2]", "[DRAWER KICK pin 2]", "[BEEP x2]", "---- PARTIAL CUT ----"} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in\n%s", want, got)
		}
	}
}

func TestTextTabs(t *testing.T) {
	if got := text("a\tb\n", 80); got != "a       b\n" {
		t.Fatalf("got %q", got)
	}
	if got := text("\x1bD\x03\x00a\tb\n", 80); got != "a  b\n" {
		t.Fatalf("got %q", got)
	}
}

func TestDots(t *testing.T) {
	if Dots(58) != 384 || Dots(80) != 576 {
		t.Fatal("wrong dots")
	}
}
