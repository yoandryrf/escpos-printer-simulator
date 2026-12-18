package escpos

import "testing"

func TestBarcodeForms(t *testing.T) {
	ops := Decode([]byte("\x1dh\x50\x1dw\x02\x1dH\x02\x1df\x01\x1dk\x02400638133393\x00\x1dkI\x05{B123"))
	var bcs []*Barcode
	for _, op := range ops {
		if op.Kind == KindBarcode {
			bcs = append(bcs, op.Barcode)
		}
	}
	if len(bcs) != 2 {
		t.Fatalf("got %v", kinds(ops))
	}
	if b := bcs[0]; b.Type != "EAN13" || b.Data != "400638133393" || b.Height != 80 || b.ModuleWidth != 2 || b.HRIPos != 2 || b.HRIFont != 1 {
		t.Fatalf("form A %+v", b)
	}
	if b := bcs[1]; b.Type != "CODE128" || b.Data != "{B123" {
		t.Fatalf("form B %+v", b)
	}
	if ops := Decode([]byte("\x1dk\x20x")); ops[0].Warning == "" {
		t.Fatal("unknown barcode type must warn")
	}
}

func TestQR(t *testing.T) {
	data := []byte("\x1d(k\x04\x001A2\x00" + "\x1d(k\x03\x001C\x06" + "\x1d(k\x03\x001E1" +
		"\x1d(k\x0c\x001P0https://x" + "\x1d(k\x03\x001Q0")
	ops := Decode(data)
	last := ops[len(ops)-1]
	if last.Kind != KindQR || last.QR.Data != "https://x" || last.QR.Size != 6 || last.QR.EC != "M" || last.QR.Model != 2 {
		t.Fatalf("got %+v", last.QR)
	}
	if ops := Decode([]byte("\x1d(k\x03\x001Q0")); ops[0].Warning == "" {
		t.Fatal("print without data must warn")
	}
	if ops := Decode([]byte("\x1d(k\x03\x000A0")); ops[0].Warning == "" {
		t.Fatal("PDF417 must warn")
	}
}

func TestEvents(t *testing.T) {
	ops := Decode([]byte("\x1bp\x00\x19\xfa\x1bp\x01\x10\x10\x1bB\x03\x02\x10\x14\x01\x00\x05"))
	if ops[0].Kick.Pin != 2 || ops[0].Kick.OnMs != 50 || ops[1].Kick.Pin != 5 || ops[2].Beep.Times != 3 || ops[2].Beep.Ms != 200 || ops[3].Kind != KindDrawerKick {
		t.Fatalf("got %+v", ops)
	}
}

func TestStatusQueries(t *testing.T) {
	ops := Decode([]byte("\x10\x04\x01\x10\x04\x04\x1dI\x43\x1dr\x01\x1bv\x1da\xff\x10\x05\x02"))
	want := []Query{{"dle_eot", 1}, {"dle_eot", 4}, {"gs_i", 67}, {"gs_r", 1}, {"esc_v", 0}}
	for i, q := range want {
		if ops[i].Kind != KindStatusQuery || *ops[i].Query != q {
			t.Fatalf("op %d: %+v", i, ops[i])
		}
	}
	if ops[5].Kind != KindASB || ops[5].N != 255 || ops[6].Kind != KindRealtime || ops[6].N != 2 {
		t.Fatalf("got %+v", ops[5:])
	}
}

func TestStatusQueryMidTextIsImmediate(t *testing.T) {
	d := NewDecoder()
	ops := d.Feed([]byte("Hello\x10\x04\x01"))
	if len(ops) != 2 || ops[1].Kind != KindStatusQuery {
		t.Fatalf("query must be emitted without waiting for more data: %+v", ops)
	}
}
