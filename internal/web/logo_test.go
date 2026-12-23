package web

import (
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

// storeLogo stores an 8x8 logo 1 whose eight columns are all col.
func storeLogo(col string) string {
	s := "\x1cq\x01\x01\x00\x01\x00"
	for i := 0; i < 8; i++ {
		s += col
	}
	return s
}

const printLogo = "\x1cp\x01\x00"

// logoSum returns the checksum of the image printed by job id, or "" if it printed none.
func (e *env) logoSum(t *testing.T, id string) string {
	t.Helper()
	var d struct{ Ops []escpos.Op }
	e.get(t, "/api/jobs/"+id, &d)
	for _, op := range d.Ops {
		if op.Image != nil {
			return op.Image.Sum
		}
	}
	return ""
}

func TestLogosStayInThePrinter(t *testing.T) {
	e := newEnv(t)
	missing := e.printJob(t, printLogo)
	if len(missing.Warnings) != 1 || e.logoSum(t, missing.ID) != "" {
		t.Fatalf("a logo nobody stored must warn: %+v", missing)
	}
	e.printJob(t, storeLogo("\xff"))
	first := e.printJob(t, printLogo)
	sum := e.logoSum(t, first.ID)
	if sum == "" || len(first.Warnings) != 0 {
		t.Fatalf("the logo of an earlier job must print: %+v", first)
	}
	e.printJob(t, storeLogo("\x01"))
	second := e.printJob(t, printLogo)
	if s := e.logoSum(t, second.ID); s == "" || s == sum {
		t.Fatalf("new logo not used: %q", s)
	}
	if e.logoSum(t, first.ID) != sum || e.logoSum(t, missing.ID) != "" {
		t.Fatal("storing a new logo changed old tickets")
	}
	if e.do(t, "DELETE", "/api/printers/kitchen/jobs", "").StatusCode != 204 {
		t.Fatal("delete failed")
	}
	if again := e.printJob(t, printLogo); e.logoSum(t, again.ID) == "" {
		t.Fatal("clearing the jobs must keep the logos")
	}
}

func TestLogosSurviveRestart(t *testing.T) {
	dir := t.TempDir()
	logos, _ := func() (escpos.Logos, bool) {
		d := escpos.NewDecoder()
		d.Feed([]byte(storeLogo("\xff")))
		return d.Logos()
	}()
	open := func() *jobstore.Store {
		s, err := jobstore.Open(dir, jobstore.Retention{Count: 1}, events.New())
		if err != nil {
			t.Fatal(err)
		}
		return s
	}
	s := open()
	if err := s.SavePrinterLogos("kitchen", logos); err != nil {
		t.Fatal(err)
	}
	job := jobstore.Job{ID: s.NewID("kitchen", time.Now()), Printer: "kitchen", StartedAt: time.Now(), Logos: logos}
	if err := s.Save(job, []byte(printLogo)); err != nil {
		t.Fatal(err)
	}
	s = open()
	if l, err := s.PrinterLogos("kitchen"); err != nil || len(l) != 1 {
		t.Fatalf("printer logos %v, err %v", l, err)
	}
	if ops, err := s.Ops(job.ID); err != nil || ops[0].Image == nil {
		t.Fatalf("job ops %+v, err %v", ops, err)
	}
	if l, err := s.PrinterLogos("other"); err != nil || len(l) != 0 {
		t.Fatalf("a new printer has no logos: %v, err %v", l, err)
	}
}
