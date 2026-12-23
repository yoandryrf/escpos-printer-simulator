package escpos

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"
)

// fsq stores two logos: 1 is an 8x8 black square and 2 a 16x8 one with only its first column black.
const fsq = "\x1cq\x02\x01\x00\x01\x00\xff\xff\xff\xff\xff\xff\xff\xff" +
	"\x02\x00\x01\x00\xff\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00\x00"

// gsStore stores an 8x2 black logo with key G1.
const gsStore = "\x1d(L\x0d\x000C0G1\x01\x08\x00\x02\x001\xff\xff"

func last(ops []Op) Op { return ops[len(ops)-1] }

func TestLogoFSq(t *testing.T) {
	op := last(Decode([]byte(fsq + "\x1cp\x02\x03")))
	if op.Kind != KindImage || op.Warning != "" || op.Image.Width != 16 || op.Image.Height != 8 || op.Image.ScaleX != 2 || op.Image.ScaleY != 2 {
		t.Fatalf("op %+v image %+v", op, op.Image)
	}
	if !op.Image.At(0, 7) || op.Image.At(1, 0) {
		t.Fatal("wrong dots")
	}
	if op := last(Decode([]byte(fsq + "\x1b@\x1cp\x01\x00"))); op.Kind != KindImage {
		t.Fatalf("ESC @ must keep the logos: %+v", op)
	}
}

func TestLogoGSParenL(t *testing.T) {
	const print = "\x1d(L\x06\x000EG1\x02\x01"
	op := last(Decode([]byte(gsStore + print)))
	if op.Kind != KindImage || op.Image.Width != 8 || op.Image.Height != 2 || op.Image.ScaleX != 2 || op.Image.ScaleY != 1 {
		t.Fatalf("op %+v", op)
	}
	for name, del := range map[string]string{"one": "\x1d(L\x04\x000BG1", "all": "\x1d(L\x05\x000ACLR"} {
		if op := last(Decode([]byte(gsStore + del + print))); op.Kind != KindMissingLogo {
			t.Errorf("delete %s: %+v", name, op)
		}
	}
	if op := last(Decode([]byte("\x1d8L\x0d\x00\x00\x000C0G1\x01\x08\x00\x02\x001\xff\xff" + print))); op.Kind != KindImage {
		t.Errorf("GS 8 L: %+v", op)
	}
}

func TestMissingLogoWarns(t *testing.T) {
	for _, in := range []string{"\x1cp\x05\x00", "\x1d(L\x06\x000EZ9\x01\x01"} {
		if op := last(Decode([]byte(in))); op.Kind != KindMissingLogo || op.Warning == "" || op.Text == "" {
			t.Errorf("%q: %+v", in, op)
		}
	}
}

func TestLogosAcrossJobs(t *testing.T) {
	d := NewDecoder()
	d.Feed([]byte(fsq + gsStore))
	stored, changed := d.Logos()
	if !changed || len(stored) != 3 {
		t.Fatalf("stored %v changed %v", stored, changed)
	}
	// Prints 1, replaces every FS logo with a new 1, prints it and then the now missing 2.
	job := []byte("\x1cp\x01\x00\x1cq\x01\x01\x00\x01\x00\x01\x00\x00\x00\x00\x00\x00\x00\x1cp\x01\x00\x1cp\x02\x00")
	d = NewDecoderWith(stored)
	ops := append(d.Feed(job), d.Close()...)
	used := d.UsedLogos()
	if len(used) != 1 || ops[0].Image.Sum == ops[2].Image.Sum || ops[3].Kind != KindMissingLogo || len(stored) != 3 {
		t.Fatalf("used %v, stored %d, ops %+v", used, len(stored), ops)
	}
	data, err := json.Marshal(used)
	if err != nil {
		t.Fatal(err)
	}
	var back Logos
	if err := json.Unmarshal(data, &back); err != nil {
		t.Fatal(err)
	}
	if again := DecodeWith(job, back); !reflect.DeepEqual(again, ops) {
		t.Fatalf("a job decoded with the logos it used must not change:\n%+v\n%+v", again, ops)
	}
}

func TestLogosBadJSON(t *testing.T) {
	var l Logos
	for _, in := range []string{`{"1":{"width":80,"height":80,"bits":"AA=="}}`, `{"1":{"width":-8,"height":-1,"bits":"AA=="}}`} {
		if json.Unmarshal([]byte(in), &l) == nil {
			t.Errorf("%s must be rejected", in)
		}
	}
}

func TestLogoMemoryIsLimited(t *testing.T) {
	big := append([]byte("\x1cq\x01\x00\x01\x00\x02"), make([]byte, 256*512*8)...) // 1 MB
	d := NewDecoder()
	d.Feed([]byte(gsStore))
	if op := last(d.Feed(big)); op.Warning == "" {
		t.Fatalf("storing past the limit must warn: %+v", op)
	}
	if l, _ := d.Logos(); len(l) != 1 {
		t.Fatalf("%d logos, want only the first", len(l))
	}
}

func TestManyLogosAreFast(t *testing.T) {
	var job []byte
	for i := 0; i < 50000; i++ {
		job = append(job, "\x1d(L\x0c\x000C0"...)
		job = append(job, byte(32+i/95%95), byte(32+i%95))
		job = append(job, "\x01\x08\x00\x01\x001\xff"...)
	}
	start := time.Now()
	d := NewDecoder()
	d.Feed(job)
	t.Logf("50000 logos stored in %v", time.Since(start))
	if l, _ := d.Logos(); len(l) > maxLogos {
		t.Fatalf("%d logos stored, limit %d", len(l), maxLogos)
	}
	if e := time.Since(start); e > 2*time.Second {
		t.Fatalf("took %v", e)
	}
}

func TestLogoMemoryIsFreed(t *testing.T) {
	big := append([]byte("\x1cq\x01\x00\x01\x00\x01"), make([]byte, 256*256*8)...) // half the memory
	stored, _ := func() (Logos, bool) { d := NewDecoder(); d.Feed(big); return d.Logos() }()
	d := NewDecoderWith(stored)
	for i := 0; i < 5; i++ { // each one replaces the last, so it always fits
		for _, op := range d.Feed([]byte(string(big) + gsStore + gsStore + "\x1d(L\x04\x000BG1\x1d(L\x04\x000BG1")) {
			if op.Warning != "" {
				t.Fatalf("round %d: %+v", i, op)
			}
		}
	}
	if want := len(stored["#1"].Bits); d.logoBytes != want || len(d.logos) != 1 {
		t.Fatalf("%d bytes in %d logos, want %d in 1", d.logoBytes, len(d.logos), want)
	}
}
