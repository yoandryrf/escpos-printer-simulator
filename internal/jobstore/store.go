// Package jobstore persists print jobs as <dir>/<printer>/<stamp>.bin plus .json metadata,
// keeps an in-memory index, applies retention and lets callers wait for jobs.
package jobstore

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
)

// Status is the lifecycle state of a job.
type Status string

const (
	StatusReceiving Status = "receiving"
	StatusHeld      Status = "held"
	StatusPrinted   Status = "printed"
	StatusAborted   Status = "aborted"
)

// Event is a non-printing action inside a job (drawer kick, beep, cut).
type Event struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
	Offset int    `json:"offset"`
}

// Job is the metadata of one connection's data.
type Job struct {
	ID         string    `json:"id"`
	Printer    string    `json:"printer"`
	Client     string    `json:"client"`
	StartedAt  time.Time `json:"started_at"`
	EndedAt    time.Time `json:"ended_at"`
	DurationMs int64     `json:"duration_ms"`
	Bytes      int       `json:"bytes"`
	Status     Status    `json:"status"`
	EndReason  string    `json:"end_reason"`
	Warnings   []string  `json:"warnings"`
	Events     []Event   `json:"events"`
	// Logos are the printer logos the job used but did not store itself. Save keeps them in their own
	// file; jobs read back from the store leave this empty and Ops applies them.
	Logos escpos.Logos `json:"-"`
}

// Retention limits stored jobs per printer. Zero disables a limit.
type Retention struct {
	Count int
	Age   time.Duration
}

// Store is safe for concurrent use.
type Store struct {
	dir string
	ret Retention
	bus *events.Bus

	mu      sync.Mutex
	jobs    map[string][]*Job
	byID    map[string]*Job
	seq     int
	changed chan struct{}
}

// Open creates dir if needed, loads existing job metadata and applies retention.
func Open(dir string, r Retention, bus *events.Bus) (*Store, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("jobs dir: %w", err)
	}
	s := &Store{dir: dir, ret: r, bus: bus, jobs: map[string][]*Job{}, byID: map[string]*Job{}, changed: make(chan struct{})}
	files, err := filepath.Glob(filepath.Join(dir, "*", "*.json"))
	if err != nil {
		return nil, err
	}
	for _, f := range files {
		data, err := os.ReadFile(f)
		if err != nil {
			continue
		}
		var j Job
		if json.Unmarshal(data, &j) != nil || j.ID == "" || j.Printer == "" {
			continue
		}
		s.jobs[j.Printer] = append(s.jobs[j.Printer], &j)
		s.byID[j.ID] = &j
		s.seq++
	}
	for p, list := range s.jobs {
		sort.Slice(list, func(a, b int) bool {
			if !list[a].StartedAt.Equal(list[b].StartedAt) {
				return list[a].StartedAt.Before(list[b].StartedAt)
			}
			return list[a].ID < list[b].ID
		})
		s.applyRetention(p)
	}
	return s, nil
}

// NewID returns a unique job ID: <printer>-<UTC stamp with ms>-<seq>.
func (s *Store) NewID(printer string, t time.Time) string {
	s.mu.Lock()
	s.seq++
	n := s.seq
	s.mu.Unlock()
	return fmt.Sprintf("%s-%s-%04d", printer, t.UTC().Format("20060102T150405.000"), n%10000)
}

// base returns the file path without extension for a job.
func (s *Store) base(j *Job) string {
	return filepath.Join(s.dir, j.Printer, strings.TrimPrefix(j.ID, j.Printer+"-"))
}

// Save writes raw bytes and metadata, indexes the job, applies retention and publishes job.finished.
func (s *Store) Save(job Job, raw []byte) error {
	j := job
	if err := os.MkdirAll(filepath.Join(s.dir, j.Printer), 0o755); err != nil {
		return err
	}
	if err := os.WriteFile(s.base(&j)+".bin", raw, 0o644); err != nil {
		return err
	}
	if len(j.Logos) > 0 {
		if err := writeLogos(s.base(&j)+".logos", j.Logos); err != nil {
			return err
		}
		j.Logos = nil
	}
	if err := s.writeMeta(&j); err != nil {
		return err
	}
	s.mu.Lock()
	s.jobs[j.Printer] = append(s.jobs[j.Printer], &j)
	s.byID[j.ID] = &j
	s.applyRetention(j.Printer)
	s.notify()
	s.mu.Unlock()
	s.bus.Publish(events.Event{Type: "job.finished", Data: j})
	return nil
}

// writeMeta writes the job's .json file.
func (s *Store) writeMeta(j *Job) error {
	data, err := json.MarshalIndent(j, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.base(j)+".json", data, 0o644)
}

// MarkPrinted switches every held job of printer to printed and returns the updated jobs.
func (s *Store) MarkPrinted(printer string) []Job {
	s.mu.Lock()
	var out []Job
	for _, j := range s.jobs[printer] {
		if j.Status == StatusHeld {
			j.Status = StatusPrinted
			_ = s.writeMeta(j)
			out = append(out, *j)
		}
	}
	if len(out) > 0 {
		s.notify()
	}
	s.mu.Unlock()
	for _, j := range out {
		s.bus.Publish(events.Event{Type: "job.updated", Data: j})
	}
	return out
}

// List returns copies of printer's jobs, newest first. limit <= 0 returns all.
func (s *Store) List(printer string, limit int) []Job {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.jobs[printer]
	out := make([]Job, 0, len(list))
	for i := len(list) - 1; i >= 0 && (limit <= 0 || len(out) < limit); i-- {
		out = append(out, *list[i])
	}
	return out
}

// Get returns a copy of the job with id.
func (s *Store) Get(id string) (Job, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	j, ok := s.byID[id]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

// Raw reads the job's stored bytes.
func (s *Store) Raw(id string) ([]byte, error) {
	s.mu.Lock()
	j, ok := s.byID[id]
	s.mu.Unlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	return os.ReadFile(s.base(j) + ".bin")
}

// Ops decodes the stored job, with the printer logos it used.
func (s *Store) Ops(id string) ([]escpos.Op, error) {
	raw, err := s.Raw(id)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	j, ok := s.byID[id]
	s.mu.Unlock()
	if !ok {
		return nil, os.ErrNotExist
	}
	logos, err := readLogos(s.base(j) + ".logos")
	if err != nil {
		return nil, err
	}
	return escpos.DecodeWith(raw, logos), nil
}

// PrinterLogos returns the logos stored in printer; none if it never stored any.
func (s *Store) PrinterLogos(printer string) (escpos.Logos, error) {
	return readLogos(filepath.Join(s.dir, printer+".logos"))
}

// SavePrinterLogos replaces the logos stored in printer. They are kept apart from its jobs, so deleting
// the jobs does not delete them.
func (s *Store) SavePrinterLogos(printer string, logos escpos.Logos) error {
	return writeLogos(filepath.Join(s.dir, printer+".logos"), logos)
}

// readLogos reads a file written by writeLogos; a missing file means no logos.
func readLogos(path string) (escpos.Logos, error) {
	data, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var logos escpos.Logos
	if err := json.Unmarshal(data, &logos); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return logos, nil
}

// writeLogos writes logos to path.
func writeLogos(path string, logos escpos.Logos) error {
	data, err := json.Marshal(logos)
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

// Delete removes all jobs of printer from memory and disk and publishes job.deleted.
func (s *Store) Delete(printer string) error {
	s.mu.Lock()
	for _, j := range s.jobs[printer] {
		delete(s.byID, j.ID)
	}
	delete(s.jobs, printer)
	s.notify()
	s.mu.Unlock()
	err := os.RemoveAll(filepath.Join(s.dir, printer))
	s.bus.Publish(events.Event{Type: "job.deleted", Data: map[string]string{"printer": printer}})
	return err
}

// Wait blocks until printer has at least count jobs, then returns them newest first.
// On ctx expiry it returns the current jobs and ctx.Err().
func (s *Store) Wait(ctx context.Context, printer string, count int) ([]Job, error) {
	for {
		s.mu.Lock()
		n := len(s.jobs[printer])
		ch := s.changed
		s.mu.Unlock()
		if n >= count {
			return s.List(printer, 0), nil
		}
		select {
		case <-ch:
		case <-ctx.Done():
			return s.List(printer, 0), ctx.Err()
		}
	}
}

// notify wakes all waiters. Caller holds s.mu.
func (s *Store) notify() {
	close(s.changed)
	s.changed = make(chan struct{})
}

// applyRetention drops the oldest jobs of printer beyond the limits. Caller holds s.mu.
func (s *Store) applyRetention(printer string) {
	list := s.jobs[printer]
	cut := 0
	if s.ret.Count > 0 && len(list) > s.ret.Count {
		cut = len(list) - s.ret.Count
	}
	if s.ret.Age > 0 {
		limit := time.Now().Add(-s.ret.Age)
		for cut < len(list) && list[cut].EndedAt.Before(limit) {
			cut++
		}
	}
	for _, j := range list[:cut] {
		os.Remove(s.base(j) + ".bin")
		os.Remove(s.base(j) + ".json")
		os.Remove(s.base(j) + ".logos")
		delete(s.byID, j.ID)
	}
	s.jobs[printer] = append([]*Job(nil), list[cut:]...)
}
