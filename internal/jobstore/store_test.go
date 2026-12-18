package jobstore

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/yoandryrf/network-printer-simulator/internal/events"
)

func job(s *Store, printer string, t time.Time, status Status) Job {
	return Job{ID: s.NewID(printer, t), Printer: printer, Client: "127.0.0.1:5000", StartedAt: t, EndedAt: t, Status: status}
}

func TestSaveGetRawList(t *testing.T) {
	bus := events.New()
	ch, cancel := bus.Subscribe()
	defer cancel()
	s, err := Open(t.TempDir(), Retention{}, bus)
	if err != nil {
		t.Fatal(err)
	}
	t0 := time.Date(2026, 10, 6, 12, 0, 0, 0, time.UTC)
	a, b := job(s, "kitchen", t0, StatusPrinted), job(s, "kitchen", t0.Add(time.Second), StatusPrinted)
	if err := s.Save(a, []byte("A")); err != nil {
		t.Fatal(err)
	}
	if err := s.Save(b, []byte("BB")); err != nil {
		t.Fatal(err)
	}
	if ev := <-ch; ev.Type != "job.finished" {
		t.Fatalf("event %q", ev.Type)
	}
	list := s.List("kitchen", 0)
	if len(list) != 2 || list[0].ID != b.ID {
		t.Fatalf("list not newest-first: %+v", list)
	}
	if got, ok := s.Get(a.ID); !ok || got.Client != a.Client {
		t.Fatalf("get: %+v %v", got, ok)
	}
	raw, err := s.Raw(b.ID)
	if err != nil || string(raw) != "BB" {
		t.Fatalf("raw %q %v", raw, err)
	}
	if len(s.List("kitchen", 1)) != 1 {
		t.Fatal("limit ignored")
	}
}

func TestReloadAndRetention(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, Retention{}, events.New())
	t0 := time.Now().Add(-time.Hour)
	for i := 0; i < 5; i++ {
		j := job(s, "bar", t0.Add(time.Duration(i)*time.Second), StatusPrinted)
		if err := s.Save(j, []byte{byte(i)}); err != nil {
			t.Fatal(err)
		}
	}
	s2, err := Open(dir, Retention{Count: 3}, events.New())
	if err != nil {
		t.Fatal(err)
	}
	list := s2.List("bar", 0)
	if len(list) != 3 {
		t.Fatalf("want 3 after retention, got %d", len(list))
	}
	files, _ := filepath.Glob(filepath.Join(dir, "bar", "*.bin"))
	if len(files) != 3 {
		t.Fatalf("want 3 .bin files on disk, got %d", len(files))
	}
	s3, _ := Open(dir, Retention{Age: 30 * time.Minute}, events.New())
	if n := len(s3.List("bar", 0)); n != 0 {
		t.Fatalf("age retention kept %d", n)
	}
}

func TestMarkPrintedAndDelete(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, Retention{}, events.New())
	h := job(s, "k", time.Now(), StatusHeld)
	s.Save(h, []byte("x"))
	updated := s.MarkPrinted("k")
	if len(updated) != 1 || updated[0].Status != StatusPrinted {
		t.Fatalf("got %+v", updated)
	}
	if j, _ := s.Get(h.ID); j.Status != StatusPrinted {
		t.Fatal("index not updated")
	}
	if err := s.Delete("k"); err != nil {
		t.Fatal(err)
	}
	if len(s.List("k", 0)) != 0 {
		t.Fatal("not deleted")
	}
	if _, err := os.Stat(filepath.Join(dir, "k")); !os.IsNotExist(err) {
		t.Fatal("dir still exists")
	}
}

func TestWait(t *testing.T) {
	s, _ := Open(t.TempDir(), Retention{}, events.New())
	go func() {
		time.Sleep(50 * time.Millisecond)
		s.Save(job(s, "w", time.Now(), StatusPrinted), []byte("1"))
	}()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	jobs, err := s.Wait(ctx, "w", 1)
	if err != nil || len(jobs) != 1 {
		t.Fatalf("%v %v", jobs, err)
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel2()
	if _, err := s.Wait(ctx2, "w", 5); err == nil {
		t.Fatal("expected timeout")
	}
}
