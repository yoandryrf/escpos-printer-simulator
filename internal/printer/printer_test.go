package printer

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/config"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

// newTestPrinter starts a printer on 127.0.0.1:<random port>; mod may adjust the config first.
func newTestPrinter(t *testing.T, mod func(*config.Printer)) (*Printer, *jobstore.Store) {
	t.Helper()
	cfg := config.Printer{Name: "test", Bind: "127.0.0.1", Port: 0, Width: 80, IdleTimeout: 2 * time.Second, BusyPolicy: "queue",
		Identity: config.Identity{Model: "TM-T20II", Firmware: "1.00", Maker: "EPSON", Serial: "SIM-TEST"}}
	if mod != nil {
		mod(&cfg)
	}
	bus := events.New()
	store, err := jobstore.Open(t.TempDir(), jobstore.Retention{}, bus)
	if err != nil {
		t.Fatal(err)
	}
	p := New(cfg, store, bus, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	return p, store
}

// waitJobs blocks until the test printer has n jobs or fails after 5 s.
func waitJobs(t *testing.T, s *jobstore.Store, n int) []jobstore.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jobs, err := s.Wait(ctx, "test", n)
	if err != nil {
		t.Fatalf("waiting for %d jobs: have %d: %v", n, len(jobs), err)
	}
	return jobs
}

// send dials the printer, writes data and closes.
func send(t *testing.T, addr string, data []byte) {
	t.Helper()
	c, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := c.Write(data); err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestCaptureOneJob(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	send(t, p.Addr(), []byte("\x1b@Hello\n"))
	j := waitJobs(t, s, 1)[0]
	if j.Bytes != 8 || j.EndReason != "eof" || j.Status != jobstore.StatusPrinted || !strings.HasPrefix(j.Client, "127.0.0.1:") {
		t.Fatalf("got %+v", j)
	}
	raw, _ := s.Raw(j.ID)
	if string(raw) != "\x1b@Hello\n" {
		t.Fatalf("raw %q", raw)
	}
}

func TestEmptyConnectionIsNotAJob(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	c, _ := net.Dial("tcp", p.Addr())
	c.Close()
	send(t, p.Addr(), []byte("x"))
	if jobs := waitJobs(t, s, 1); len(jobs) != 1 || jobs[0].Bytes != 1 {
		t.Fatalf("got %+v", jobs)
	}
}

func TestIdleTimeoutEndsJob(t *testing.T) {
	p, s := newTestPrinter(t, func(c *config.Printer) { c.IdleTimeout = 200 * time.Millisecond })
	c, _ := net.Dial("tcp", p.Addr())
	defer c.Close()
	c.Write([]byte("open"))
	j := waitJobs(t, s, 1)[0]
	if j.EndReason != "idle_timeout" {
		t.Fatalf("end reason %q", j.EndReason)
	}
}

func TestQueuedConnectionsAreSequential(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	a, _ := net.Dial("tcp", p.Addr())
	a.Write([]byte("A1"))
	time.Sleep(50 * time.Millisecond)
	send(t, p.Addr(), []byte("BBBB"))
	time.Sleep(100 * time.Millisecond)
	a.Write([]byte("A2"))
	a.Close()
	jobs := waitJobs(t, s, 2)
	first, second := jobs[1], jobs[0]
	if first.Bytes != 4 || second.Bytes != 4 {
		t.Fatalf("bytes: %+v", jobs)
	}
	ra, _ := s.Raw(first.ID)
	if string(ra) != "A1A2" || second.StartedAt.Before(first.EndedAt) {
		t.Fatalf("not sequential: first=%q %+v second=%+v", ra, first, second)
	}
}

func TestManyConcurrentClients(t *testing.T) {
	p, s := newTestPrinter(t, nil)
	for i := 0; i < 10; i++ {
		go func() {
			c, err := net.Dial("tcp", p.Addr())
			if err != nil {
				t.Error(err)
				return
			}
			c.Write([]byte("job\n"))
			c.Close()
		}()
	}
	if n := len(waitJobs(t, s, 10)); n != 10 {
		t.Fatalf("got %d", n)
	}
}

func TestBusyRefuseResetsSecondClient(t *testing.T) {
	p, _ := newTestPrinter(t, func(c *config.Printer) { c.BusyPolicy = "refuse" })
	a, _ := net.Dial("tcp", p.Addr())
	defer a.Close()
	a.Write([]byte("busy"))
	time.Sleep(50 * time.Millisecond)
	b, err := net.Dial("tcp", p.Addr())
	if errors.Is(err, syscall.ECONNRESET) {
		return // reset before Dial returned
	}
	if err != nil {
		t.Fatal(err)
	}
	defer b.Close()
	b.SetReadDeadline(time.Now().Add(time.Second))
	_, err = b.Read(make([]byte, 1))
	if err == nil {
		t.Fatal("second client was not reset")
	}
	if ne, ok := err.(net.Error); ok && ne.Timeout() {
		t.Fatal("second client hung instead of reset")
	}
}

func TestPortInUseNamesPrinter(t *testing.T) {
	p, _ := newTestPrinter(t, nil)
	_, port, _ := net.SplitHostPort(p.Addr())
	_, err := newPrinterOnPort(port)
	if err == nil || !strings.Contains(err.Error(), "printer clash") {
		t.Fatalf("got %v", err)
	}
}

// newPrinterOnPort tries to start a second printer named "clash" on an existing port.
func newPrinterOnPort(port string) (*Printer, error) {
	var portNum int
	for _, c := range port {
		portNum = portNum*10 + int(c-'0')
	}
	cfg := config.Printer{Name: "clash", Bind: "127.0.0.1", Port: portNum, Width: 80, IdleTimeout: time.Second, BusyPolicy: "queue"}
	bus := events.New()
	store, _ := jobstore.Open(os.TempDir()+"/printersim-clash", jobstore.Retention{}, bus)
	p := New(cfg, store, bus, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return p, p.Start()
}
