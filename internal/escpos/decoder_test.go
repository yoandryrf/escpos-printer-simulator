package escpos

import (
	"bytes"
	"reflect"
	"strings"
	"testing"
	"time"
)

// kinds returns the Kind of each op.
func kinds(ops []Op) []Kind {
	out := make([]Kind, len(ops))
	for i, op := range ops {
		out[i] = op.Kind
	}
	return out
}

// lastStyle returns the style of the last op that carries one.
func lastStyle(t *testing.T, ops []Op) Style {
	t.Helper()
	for i := len(ops) - 1; i >= 0; i-- {
		if ops[i].Style != nil {
			return *ops[i].Style
		}
	}
	t.Fatal("no style op")
	return Style{}
}

func TestNULAndCRIgnored(t *testing.T) {
	ops := Decode([]byte("\x00\x00\x00\x1b@Hi\r\n"))
	if got := kinds(ops); !reflect.DeepEqual(got, []Kind{KindInit, KindText, KindLF}) {
		t.Fatalf("got %v", got)
	}
	if ops[0].Offset != 3 || ops[1].Text != "Hi" || ops[1].Offset != 5 || ops[1].Len != 2 || ops[1].Hex != "4869" {
		t.Fatalf("got %+v", ops[:2])
	}
}

func TestTextStyles(t *testing.T) {
	ops := Decode([]byte("\x1bE\x01\x1b-\x02\x1bG\x01\x1dB\x01\x1d!\x11\x1bM\x01\x1ba\x01\x1b{\x01\x1b3\x40X"))
	st := lastStyle(t, ops)
	want := DefaultStyle()
	want.Bold, want.Underline, want.DoubleStrike, want.Reverse = true, 2, true, true
	want.Width, want.Height, want.Font, want.Justify, want.UpsideDown, want.LineSpacing = 2, 2, 1, 1, true, 0x40
	if !reflect.DeepEqual(st, want) {
		t.Fatalf("\n got %+v\nwant %+v", st, want)
	}
	if ops[len(ops)-1].Kind != KindText || ops[len(ops)-1].Style.Bold != true {
		t.Fatal("text op must carry style")
	}
}

func TestPrintModeAndInitReset(t *testing.T) {
	st := lastStyle(t, Decode([]byte("\x1b!\xb9")))
	if st.Font != 1 || !st.Bold || st.Height != 2 || st.Width != 2 || st.Underline != 1 {
		t.Fatalf("ESC ! got %+v", st)
	}
	st = lastStyle(t, Decode([]byte("\x1b!\xb9\x1b@")))
	if !reflect.DeepEqual(st, DefaultStyle()) {
		t.Fatalf("ESC @ did not reset: %+v", st)
	}
}

func TestFeedsCutsTabs(t *testing.T) {
	ops := Decode([]byte("\x1bd\x03\x1bJ\x18\x1dV\x00\x1dV\x01\x1dVA\x10\x1dVB\x05\x1bi\x1bD\x04\x0a\x00\t"))
	want := []Kind{KindFeedLines, KindFeedDots, KindCut, KindCut, KindCut, KindCut, KindCut, KindStyle, KindTab}
	if got := kinds(ops); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v", got)
	}
	if ops[0].N != 3 || ops[1].N != 24 || ops[2].Cut.Partial || !ops[3].Cut.Partial ||
		ops[4].Cut.Partial || ops[4].Cut.FeedDots != 16 || !ops[5].Cut.Partial || !ops[6].Cut.Partial {
		t.Fatalf("got %+v", ops)
	}
	if !reflect.DeepEqual(ops[7].Style.Tabs, []int{4, 10}) {
		t.Fatalf("tabs %v", ops[7].Style.Tabs)
	}
}

func TestCodePages(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"\x1bt\x13\xd5 \xa4", "€ ñ"}, // CP858
		{"\x1bt\x10\x80 \xe1", "€ á"}, // WPC1252
		{"\x1bt\x02\xa4", "ñ"},        // CP850
		{"\x82", "é"},                 // CP437 default
		{"\x1bR\x07#", "₧"},           // Spain I
		{"\x1bR\x02[\\]", "ÄÖÜ"},      // Germany
	}
	for _, c := range cases {
		ops := Decode([]byte(c.in))
		if got := ops[len(ops)-1].Text; got != c.want {
			t.Errorf("%q: got %q want %q", c.in, got, c.want)
		}
	}
	ops := Decode([]byte("\x1bt\x13\x1bt\x63\xd5"))
	if ops[1].Warning == "" || ops[2].Text != "€" {
		t.Fatalf("unsupported code page must warn and keep CP858: %+v", ops)
	}
}

func TestIntlSetsHaveTwelveRunes(t *testing.T) {
	for n, s := range intlSets {
		if len([]rune(s)) != 12 {
			t.Errorf("set %d has %d runes", n, len([]rune(s)))
		}
	}
}

func TestUnknownCommandsSkippedByLength(t *testing.T) {
	ops := Decode([]byte("\x1b\x7fA\x1b$\x10\x00B\x1d(Z\x02\x00xyC\x1dP\x01\x02D"))
	var text strings.Builder
	warnings := 0
	for _, op := range ops {
		text.WriteString(op.Text)
		if op.Warning != "" {
			warnings++
		}
	}
	if text.String() != "ABCD" || warnings != 4 {
		t.Fatalf("text %q warnings %d ops %+v", text.String(), warnings, ops)
	}
}

func TestByteByByteEqualsWhole(t *testing.T) {
	data := []byte("\x00\x1b@\x1ba\x01Hello \x1bE\x01World\n\x1dk\x04ABC\x00\x1d(k\x03\x001E1\x1dv0\x00\x01\x00\x02\x00\xff\x80\x1dVA\x03")
	whole := Decode(data)
	d := NewDecoder()
	var parts []Op
	for i := range data {
		parts = append(parts, d.Feed(data[i:i+1])...)
	}
	parts = append(parts, d.Close()...)
	if !reflect.DeepEqual(whole, parts) {
		t.Fatalf("\nwhole %+v\nparts %+v", whole, parts)
	}
}

func TestFarNULIsNotSearchedWhole(t *testing.T) {
	for name, data := range map[string][]byte{
		"GS k form A": append(append([]byte("\x1dk\x04"), bytes.Repeat([]byte("A"), 300)...), 0),
		"ESC D":       append(append([]byte("\x1bD"), bytes.Repeat([]byte{1}, 40)...), 0),
	} {
		whole := Decode(data)
		d := NewDecoder()
		var parts []Op
		for i := range data {
			parts = append(parts, d.Feed(data[i:i+1])...)
		}
		parts = append(parts, d.Close()...)
		if !reflect.DeepEqual(whole, parts) {
			t.Errorf("%s: whole and byte-by-byte decoding differ\nwhole %d ops\nparts %d ops", name, len(whole), len(parts))
		}
		for _, op := range whole {
			if op.Barcode != nil && len(op.Barcode.Data) > 255 {
				t.Errorf("%s: barcode with %d bytes of data", name, len(op.Barcode.Data))
			}
		}
	}
}

func TestTruncatedAtClose(t *testing.T) {
	d := NewDecoder()
	ops := d.Feed([]byte("OK\n\x1dv0\x00\x10\x00\x10\x00\xff"))
	if len(ops) != 2 {
		t.Fatalf("incomplete image must wait: %+v", ops)
	}
	ops = d.Close()
	if len(ops) != 1 || ops[0].Kind != KindUnknown || !strings.Contains(ops[0].Warning, "ended inside a command") {
		t.Fatalf("got %+v", ops)
	}
}

func TestHexIsTruncatedForLongOps(t *testing.T) {
	ops := Decode(append([]byte("\x1dv0\x00\x08\x00\x08\x00"), make([]byte, 64)...))
	if ops[0].Len != 72 || !strings.HasSuffix(ops[0].Hex, "…") {
		t.Fatalf("got len %d hex %q", ops[0].Len, ops[0].Hex)
	}
}

// feedChunks decodes data in 4 KB pieces, like a printer connection, and returns the time it took.
func feedChunks(data []byte) ([]Op, time.Duration) {
	start := time.Now()
	d := NewDecoder()
	var ops []Op
	for i := 0; i < len(data); i += 4096 {
		ops = append(ops, d.Feed(data[i:min(i+4096, len(data))])...)
	}
	return append(ops, d.Close()...), time.Since(start)
}

func TestLongTextRunIsSplitAndFast(t *testing.T) {
	data := bytes.Repeat([]byte("A"), 8<<20)
	ops, took := feedChunks(data)
	if took > time.Second {
		t.Fatalf("8 MB of text took %v", took)
	}
	if len(ops) != (8<<20)/maxTextRun || len(ops[0].Text) != maxTextRun {
		t.Fatalf("got %d ops, first %d bytes", len(ops), len(ops[0].Text))
	}
	whole := Decode(data[:3*maxTextRun+10])
	chunked, _ := feedChunks(data[:3*maxTextRun+10])
	if !reflect.DeepEqual(whole, chunked) {
		t.Fatal("chunked and whole decoding differ")
	}
}

func TestPendingImageIsFast(t *testing.T) {
	// GS v 0 with 72 bytes x 60000 rows announced; 4 MB arrive before the job ends.
	data := append([]byte("\x1dv0\x00\x48\x00\x60\xea"), make([]byte, 4<<20)...)
	if _, took := feedChunks(data); took > time.Second {
		t.Fatalf("4 MB of pending image took %v", took)
	}
}
