package escpos

import "testing"

func TestPositionCommands(t *testing.T) {
	ops := Decode([]byte("\x1b$\x90\x01\x1b\\\xf4\xff\x1b\\\x0c\x00"))
	want := []Move{{Dots: 400}, {Relative: true, Dots: -12}, {Relative: true, Dots: 12}}
	if len(ops) != len(want) {
		t.Fatalf("ops %+v", ops)
	}
	for i, op := range ops {
		if op.Kind != KindPosition || op.Warning != "" || op.Move == nil || *op.Move != want[i] {
			t.Errorf("op %d: %+v, want move %+v", i, op, want[i])
		}
	}
}

func TestMarginsAndReset(t *testing.T) {
	ops := Decode([]byte("\x1dL\x18\x00\x1dW\x2c\x01A\n\x1b@"))
	if st := ops[1].Style; st == nil || st.MarginLeft != 24 || st.PrintWidth != 300 || ops[1].Warning != "" {
		t.Fatalf("margins not set: %+v", ops[1])
	}
	if st := lastStyle(t, ops); st.MarginLeft != 0 || st.PrintWidth != 0 {
		t.Fatalf("ESC @ must restore the margins: %+v", st)
	}
}

func TestMarginsOnlyAtLineStart(t *testing.T) {
	const margin = "\x1dL\x18\x00"
	for in, applied := range map[string]bool{
		margin:                           true,
		"A\n" + margin:                   true,
		"A\x1bd\x01" + margin:            true,
		"\x1b$\x00\x00" + margin:         true,
		"A\x1b@" + margin:                true,
		"A" + margin:                     false,
		"\x1b$\x10\x00" + margin:         false,
		"\x1b*\x00\x01\x00\xff" + margin: false,
	} {
		ops := Decode([]byte(in))
		op := ops[len(ops)-1]
		if got := op.Style.MarginLeft == 24; got != applied || (op.Warning == "") != applied {
			t.Errorf("%q: applied %v, warning %q, want applied %v", in, got, op.Warning, applied)
		}
	}
}
