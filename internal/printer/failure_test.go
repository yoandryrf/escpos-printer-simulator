package printer

import (
	"errors"
	"io"
	"net"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

func TestFailureRefuseAndRecover(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	addr := p.Addr()
	info := mustPatch(t, p, Patch{Failure: &Failure{Mode: "refuse"}})
	if info.Listening {
		t.Fatal("still listening")
	}
	if _, err := net.DialTimeout("tcp", addr, time.Second); !errors.Is(err, syscall.ECONNREFUSED) {
		t.Fatalf("want connection refused, got %v", err)
	}
	mustPatch(t, p, Patch{Failure: &Failure{Mode: "none"}})
	send(t, addr, []byte("back\n"))
	waitJobs(t, s, 1)
}

func TestFailureBlackholeGivesFirewallHint(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	info := mustPatch(t, p, Patch{Failure: &Failure{Mode: "blackhole"}})
	_, port, _ := net.SplitHostPort(p.Addr())
	if info.Listening || !strings.Contains(info.FirewallHint, port) {
		t.Fatalf("got %+v", info)
	}
	if info := mustPatch(t, p, Patch{Failure: &Failure{Mode: "none"}}); info.FirewallHint != "" {
		t.Fatal("hint must disappear")
	}
}

func TestFailureHangBlocksWrites(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{Failure: &Failure{Mode: "hang"}})
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	c.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, err := c.Write(make([]byte, 64<<20))
	var ne net.Error
	if !errors.As(err, &ne) || !ne.Timeout() {
		t.Fatalf("want write timeout, got %v", err)
	}
}

func TestFailureSlow(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{Failure: &Failure{Mode: "slow", BytesPerSec: 1000}})
	send(t, p.Addr(), make([]byte, 2000))
	j := waitJobs(t, s, 1)[0]
	if j.Bytes != 2000 || j.DurationMs < 1500 {
		t.Fatalf("got %d bytes in %d ms", j.Bytes, j.DurationMs)
	}
}

func TestFailureDrop(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{Failure: &Failure{Mode: "drop", AfterBytes: 100}})
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	var err error
	for i := 0; i < 100 && err == nil; i++ {
		_, err = c.Write(make([]byte, 50))
		time.Sleep(20 * time.Millisecond)
	}
	if !errors.Is(err, syscall.ECONNRESET) && !errors.Is(err, syscall.EPIPE) {
		t.Fatalf("want reset / broken pipe, got %v", err)
	}
	j := waitJobs(t, s, 1)[0]
	if j.Bytes != 100 || j.Status != jobstore.StatusAborted || j.EndReason != "drop" {
		t.Fatalf("got %+v", j)
	}
}

func TestFailureDelay(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	mustPatch(t, p, Patch{Failure: &Failure{Mode: "delay", Ms: 500}})
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	start := time.Now()
	c.Write([]byte("\x10\x04\x01"))
	c.SetReadDeadline(time.Now().Add(3 * time.Second))
	if _, err := io.ReadFull(c, make([]byte, 1)); err != nil {
		t.Fatal(err)
	}
	if d := time.Since(start); d < 450*time.Millisecond {
		t.Fatalf("reply after %v, want >= 500ms", d)
	}
}

func TestFailureValidation(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	for _, f := range []Failure{{Mode: "explode"}, {Mode: "slow"}, {Mode: "drop"}, {Mode: "delay", Ms: -1}} {
		if _, err := p.Patch(Patch{Failure: &f}); err == nil {
			t.Errorf("%+v: expected error", f)
		}
	}
}

// sendIgnoringErrors writes data and closes; the printer may reset the connection before the end.
func sendIgnoringErrors(t *testing.T, addr string, data []byte) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	c.SetWriteDeadline(time.Now().Add(5 * time.Second))
	c.Write(data)
	c.Close()
}

func TestJobTooManyBytesIsCut(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	sendIgnoringErrors(t, p.Addr(), make([]byte, maxJobBytes+100_000))
	j := waitJobs(t, s, 1)[0]
	if j.Bytes != maxJobBytes || j.Status != jobstore.StatusAborted || j.EndReason != "too_large" {
		t.Fatalf("got %d bytes, status %s, reason %s", j.Bytes, j.Status, j.EndReason)
	}
}

// A real printer never closes the connection because a job is big: past the limit the simulator keeps
// reading and drops the rest, so the sender sees no error (only the stored job is cut).
func TestJobTooManyBytesKeepsReading(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	c, err := net.Dial("tcp", p.Addr())
	if err != nil {
		t.Fatal(err)
	}
	c.SetWriteDeadline(time.Now().Add(10 * time.Second))
	if _, err := c.Write(make([]byte, maxJobBytes+8<<20)); err != nil {
		t.Fatalf("write past the limit failed: %v", err)
	}
	c.Close()
	j := waitJobs(t, s, 1)[0]
	if j.Bytes != maxJobBytes || j.Status != jobstore.StatusAborted || j.EndReason != "too_large" {
		t.Fatalf("got %d bytes, status %s, reason %s", j.Bytes, j.Status, j.EndReason)
	}
}

func TestJobTooManyCommandsIsCut(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	sendIgnoringErrors(t, p.Addr(), []byte(strings.Repeat("\n", maxJobOps+20_000)))
	j := waitJobs(t, s, 1)[0]
	if j.Bytes >= maxJobOps+20_000 || j.Status != jobstore.StatusAborted || j.EndReason != "too_large" {
		t.Fatalf("got %d bytes, status %s, reason %s", j.Bytes, j.Status, j.EndReason)
	}
}
