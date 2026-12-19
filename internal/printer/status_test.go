package printer

import (
	"bytes"
	"io"
	"net"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/config"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

func ptr[T any](v T) *T { return &v }

// mustPatch applies pt or fails the test.
func mustPatch(t *testing.T, p *Printer, pt Patch) Info {
	t.Helper()
	info, err := p.Patch(pt)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

// query writes q and reads n reply bytes within 500 ms.
func query(t *testing.T, c net.Conn, q string, n int) []byte {
	t.Helper()
	c.Write([]byte(q))
	c.SetReadDeadline(time.Now().Add(500 * time.Millisecond))
	buf := make([]byte, n)
	if _, err := io.ReadFull(c, buf); err != nil {
		t.Fatalf("no reply to % x: %v", q, err)
	}
	return buf
}

func TestStatusBytes(t *testing.T) {
	ok := State{Online: true, Error: "none"}
	with := func(f func(*State)) State { s := ok; f(&s); return s }
	cases := []struct {
		name string
		s    State
		n    int
		want byte
	}{
		{"idle eot1", ok, 1, 0x12}, {"idle eot2", ok, 2, 0x12}, {"idle eot3", ok, 3, 0x12}, {"idle eot4", ok, 4, 0x12},
		{"drawer", with(func(s *State) { s.DrawerOpen = true }), 1, 0x16},
		{"offline", with(func(s *State) { s.Online = false }), 1, 0x1A},
		{"cover eot1", with(func(s *State) { s.CoverOpen = true }), 1, 0x1A},
		{"cover eot2", with(func(s *State) { s.CoverOpen = true }), 2, 0x16},
		{"paper out eot2", with(func(s *State) { s.PaperOut = true }), 2, 0x32},
		{"paper out eot4", with(func(s *State) { s.PaperOut = true }), 4, 0x72},
		{"near end eot4", with(func(s *State) { s.PaperNearEnd = true }), 4, 0x1E},
		{"recoverable eot2", with(func(s *State) { s.Error = "recoverable" }), 2, 0x52},
		{"recoverable eot3", with(func(s *State) { s.Error = "recoverable" }), 3, 0x1A},
		{"unrecoverable eot3", with(func(s *State) { s.Error = "unrecoverable" }), 3, 0x32},
	}
	for _, c := range cases {
		got, okReply := eotStatus(c.s, c.n)
		if !okReply || len(got) != 1 || got[0] != c.want {
			t.Errorf("%s: got % x want %02x", c.name, got, c.want)
		}
	}
	if b, _ := gsrStatus(with(func(s *State) { s.PaperOut = true }), 1); b[0] != 0x0C {
		t.Errorf("GS r 1 paper out % x", b)
	}
	if b, _ := gsrStatus(with(func(s *State) { s.DrawerOpen = true }), 50); b[0] != 0x01 {
		t.Errorf("GS r 2 drawer % x", b)
	}
	if b := asbStatus(with(func(s *State) { s.PaperOut = true })); !bytes.Equal(b, []byte{0x18, 0, 0x0C, 0}) {
		t.Errorf("ASB % x", b)
	}
	id := config.Identity{Model: "TM-T20II", Firmware: "1.00", Maker: "EPSON", Serial: "S1"}
	if b, _ := identity(id, 67); string(b) != "_TM-T20II\x00" {
		t.Errorf("GS I 67 %q", b)
	}
	if _, okReply := identity(id, 200); okReply {
		t.Error("unknown GS I must not reply")
	}
}

func TestStatusReplyMidJob(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	c.Write([]byte("\x1b@Some text"))
	start := time.Now()
	if b := query(t, c, "\x10\x04\x01", 1); b[0] != 0x12 {
		t.Fatalf("online status % x", b)
	}
	if time.Since(start) > 200*time.Millisecond {
		t.Fatal("reply too slow")
	}
	mustPatch(t, p, Patch{State: &StatePatch{PaperOut: ptr(true)}})
	if b := query(t, c, "\x10\x04\x04", 1); b[0] != 0x72 {
		t.Fatalf("paper out % x", b)
	}
}

func TestOfflineAnswersOnlyRealtime(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{State: &StatePatch{CoverOpen: ptr(true)}})
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	c.Write([]byte("\x1dr\x01"))
	c.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _ := c.Read(make([]byte, 1)); n != 0 {
		t.Fatal("GS r must not be answered while offline")
	}
	if b := query(t, c, "\x10\x04\x02", 1); b[0] != 0x16 {
		t.Fatalf("cover open % x", b)
	}
}

func TestIdentityOverSocket(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	if b := query(t, c, "\x1dIC", 10); string(b) != "_TM-T20II\x00" {
		t.Fatalf("got %q", b)
	}
	if b := query(t, c, "\x1dI\x01", 1); b[0] != 0x20 {
		t.Fatalf("model id % x", b)
	}
}

func TestASB(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	if b := query(t, c, "\x1da\xff", 4); !bytes.Equal(b, []byte{0x10, 0, 0, 0}) {
		t.Fatalf("initial ASB % x", b)
	}
	mustPatch(t, p, Patch{State: &StatePatch{CoverOpen: ptr(true)}})
	if b := query(t, c, "", 4); !bytes.Equal(b, []byte{0x38, 0, 0, 0}) {
		t.Fatalf("ASB after cover open % x", b)
	}
}

func TestHeldThenPrinted(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{State: &StatePatch{PaperOut: ptr(true)}})
	send(t, p.Addr(), []byte("held job\n"))
	j := waitJobs(t, s, 1)[0]
	if j.Status != jobstore.StatusHeld {
		t.Fatalf("status %s", j.Status)
	}
	mustPatch(t, p, Patch{State: &StatePatch{PaperOut: ptr(false)}})
	if got, _ := s.Get(j.ID); got.Status != jobstore.StatusPrinted {
		t.Fatalf("after recovery: %s", got.Status)
	}
}

func TestDLEENQRecovers(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{State: &StatePatch{Error: ptr("recoverable")}})
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	c.Write([]byte("\x10\x05\x01"))
	deadline := time.Now().Add(time.Second)
	for p.State().Error != "none" {
		if time.Now().After(deadline) {
			t.Fatal("DLE ENQ 1 did not clear a recoverable error")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestEventsAndWarningsRecorded(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	send(t, p.Addr(), []byte("Hi\n\x1bp\x00\x19\xfa\x1bB\x02\x01\x1b\x7f\x1dV\x01"))
	j := waitJobs(t, s, 1)[0]
	if len(j.Events) != 3 || j.Events[0].Kind != "drawer_kick" || j.Events[1].Kind != "beep" || j.Events[2].Kind != "cut" {
		t.Fatalf("events %+v", j.Events)
	}
	if len(j.Warnings) != 1 {
		t.Fatalf("warnings %v", j.Warnings)
	}
}

func TestEventsAreCapped(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	send(t, p.Addr(), bytes.Repeat([]byte("\x1bi"), maxEvents+50))
	j := waitJobs(t, s, 1)[0]
	if len(j.Events) != maxEvents {
		t.Fatalf("got %d events, want %d", len(j.Events), maxEvents)
	}
	if len(j.Warnings) != 1 || j.Warnings[0] != "... and 50 more events" {
		t.Fatalf("warnings %v", j.Warnings)
	}
}

func TestPatchValidation(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	for _, pt := range []Patch{
		{State: &StatePatch{Error: ptr("fire")}},
		{BusyPolicy: ptr("drop")},
		{IdleTimeout: ptr("soon")},
	} {
		if _, err := p.Patch(pt); err == nil {
			t.Errorf("%+v: expected error", pt)
		}
	}
	info := mustPatch(t, p, Patch{BusyPolicy: ptr("refuse"), IdleTimeout: ptr("1500ms")})
	if info.BusyPolicy != "refuse" || info.IdleTimeoutMs != 1500 {
		t.Fatalf("got %+v", info)
	}
}

func TestASBResetBetweenConnections(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	c1, _ := net.Dial("tcp", p.Addr())
	query(t, c1, "\x1da\xff", 4)
	c1.Close()
	waitJobs(t, s, 1)
	c2, _ := net.Dial("tcp", p.Addr())
	defer c2.Close()
	c2.Write([]byte("x"))
	time.Sleep(100 * time.Millisecond)
	mustPatch(t, p, Patch{State: &StatePatch{CoverOpen: ptr(true)}})
	c2.SetReadDeadline(time.Now().Add(300 * time.Millisecond))
	if n, _ := c2.Read(make([]byte, 4)); n != 0 {
		t.Fatal("a connection that never sent GS a must not receive ASB")
	}
}

func TestIdentity69(t *testing.T) {
	if b, ok := identity(config.Identity{}, 69); !ok || string(b) != "_\x00" {
		t.Fatalf("GS I 69 got %q %v", b, ok)
	}
}
