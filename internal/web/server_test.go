package web

import (
	"bufio"
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/yoandryrf/network-printer-simulator/internal/config"
	"github.com/yoandryrf/network-printer-simulator/internal/events"
	"github.com/yoandryrf/network-printer-simulator/internal/jobstore"
	"github.com/yoandryrf/network-printer-simulator/internal/printer"
)

type env struct {
	srv   *httptest.Server
	p     *printer.Printer
	store *jobstore.Store
}

// newEnv starts one printer named "kitchen" and the web server.
func newEnv(t *testing.T) *env {
	t.Helper()
	bus := events.New()
	store, err := jobstore.Open(t.TempDir(), jobstore.Retention{}, bus)
	if err != nil {
		t.Fatal(err)
	}
	cfg := config.Printer{Name: "kitchen", Bind: "127.0.0.1", Width: 58, IdleTimeout: time.Second, BusyPolicy: "queue",
		Identity: config.Identity{Model: "TM-T20II", Firmware: "1.00", Maker: "EPSON", Serial: "S"}}
	p := printer.New(cfg, store, bus, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := p.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { p.Close() })
	srv := httptest.NewServer(New(store, bus, []*printer.Printer{p}, []string{"printersim"}))
	t.Cleanup(srv.Close)
	return &env{srv: srv, p: p, store: store}
}

// printJob sends data to the printer and waits until it is stored.
func (e *env) printJob(t *testing.T, data string) jobstore.Job {
	t.Helper()
	c, err := net.Dial("tcp", e.p.Addr())
	if err != nil {
		t.Fatal(err)
	}
	c.Write([]byte(data))
	c.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	n := len(e.store.List("kitchen", 0)) + 1
	jobs, err := e.store.Wait(ctx, "kitchen", n)
	if err != nil {
		t.Fatal(err)
	}
	return jobs[0]
}

// get fetches path and decodes JSON into v (if non-nil); returns the response.
func (e *env) get(t *testing.T, path string, v any) *http.Response {
	t.Helper()
	res, err := http.Get(e.srv.URL + path)
	if err != nil {
		t.Fatal(err)
	}
	if v != nil {
		defer res.Body.Close()
		if err := json.NewDecoder(res.Body).Decode(v); err != nil {
			t.Fatal(err)
		}
	}
	return res
}

func TestIndexServed(t *testing.T) {
	e := newEnv(t)
	res := e.get(t, "/", nil)
	body, _ := io.ReadAll(res.Body)
	page := string(body)
	if res.StatusCode != 200 || !strings.Contains(page, "<title>PrinterSim</title>") {
		t.Fatalf("status %d", res.StatusCode)
	}
	theme, css := strings.Index(page, "printersim.theme"), strings.Index(page, "app.css")
	if theme < 0 || theme > css {
		t.Fatal("the saved theme must be applied by an inline script before app.css loads")
	}
}

func TestPrintersAndJobs(t *testing.T) {
	e := newEnv(t)
	var printers []printer.Info
	e.get(t, "/api/printers", &printers)
	if len(printers) != 1 || printers[0].Name != "kitchen" || printers[0].Width != 58 {
		t.Fatalf("got %+v", printers)
	}
	j := e.printJob(t, "\x1b@\x1ba\x01Hello\n\x1dV\x00")
	var list []jobstore.Job
	e.get(t, "/api/printers/kitchen/jobs?limit=10", &list)
	if len(list) != 1 || list[0].ID != j.ID {
		t.Fatalf("got %+v", list)
	}
	var detail struct {
		jobstore.Job
		RawBase64 string            `json:"raw_base64"`
		Ops       []json.RawMessage `json:"ops"`
		Text      string            `json:"text"`
	}
	e.get(t, "/api/jobs/"+j.ID, &detail)
	raw, _ := base64.StdEncoding.DecodeString(detail.RawBase64)
	if string(raw) != "\x1b@\x1ba\x01Hello\n\x1dV\x00" || len(detail.Ops) != 5 || !strings.Contains(detail.Text, strings.Repeat(" ", 13)+"Hello") {
		t.Fatalf("got %+v", detail)
	}
	if res := e.get(t, "/api/jobs/"+j.ID+"/png", nil); res.Header.Get("Content-Type") != "image/png" {
		t.Fatalf("png content type %q", res.Header.Get("Content-Type"))
	}
	if res := e.get(t, "/api/jobs/"+j.ID+"/raw", nil); !strings.Contains(res.Header.Get("Content-Disposition"), ".bin") {
		t.Fatal("raw must be a .bin attachment")
	}
	if res := e.get(t, "/api/jobs/nope", nil); res.StatusCode != 404 {
		t.Fatalf("unknown job: %d", res.StatusCode)
	}
	if res := e.get(t, "/api/printers/nope/jobs", nil); res.StatusCode != 404 {
		t.Fatalf("unknown printer: %d", res.StatusCode)
	}
}

func TestSSE(t *testing.T) {
	e := newEnv(t)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	req, _ := http.NewRequestWithContext(ctx, "GET", e.srv.URL+"/api/events", nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(res.Body)
	sc.Scan()
	go func() {
		if c, err := net.Dial("tcp", e.p.Addr()); err == nil {
			c.Write([]byte("hi\n"))
			c.Close()
		}
	}()
	for sc.Scan() {
		if sc.Text() == "event: job.finished" {
			return
		}
	}
	t.Fatal("no job.finished event")
}

// do sends a request with an optional JSON body and returns the response.
func (e *env) do(t *testing.T, method, path, body string) *http.Response {
	t.Helper()
	req, _ := http.NewRequest(method, e.srv.URL+path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	return res
}

func TestPatchPrinter(t *testing.T) {
	e := newEnv(t)
	res := e.do(t, "PATCH", "/api/printers/kitchen", `{"state":{"paper_out":true},"failure":{"mode":"slow","bytes_per_sec":200}}`)
	var info printer.Info
	json.NewDecoder(res.Body).Decode(&info)
	if res.StatusCode != 200 || !info.State.PaperOut || info.Failure.Mode != "slow" {
		t.Fatalf("%d %+v", res.StatusCode, info)
	}
	for _, bad := range []string{`{"state":{"error":"fire"}}`, `{"colour":"red"}`, `not json`} {
		if res := e.do(t, "PATCH", "/api/printers/kitchen", bad); res.StatusCode != 400 {
			t.Errorf("%s: status %d", bad, res.StatusCode)
		}
	}
	if res := e.do(t, "PATCH", "/api/printers/nope", `{}`); res.StatusCode != 404 {
		t.Errorf("unknown printer: %d", res.StatusCode)
	}
}

func TestWaitAndDelete(t *testing.T) {
	e := newEnv(t)
	go func() {
		time.Sleep(100 * time.Millisecond)
		e.printJob(t, "one\n")
	}()
	var jobs []jobstore.Job
	res := e.get(t, "/api/printers/kitchen/jobs/wait?count=1&timeout=5", &jobs)
	if res.StatusCode != 200 || len(jobs) != 1 {
		t.Fatalf("%d %+v", res.StatusCode, jobs)
	}
	if res := e.get(t, "/api/printers/kitchen/jobs/wait?count=5&timeout=0.2", nil); res.StatusCode != 408 {
		t.Fatalf("timeout status %d", res.StatusCode)
	}
	if res := e.do(t, "DELETE", "/api/printers/kitchen/jobs", ""); res.StatusCode != 204 {
		t.Fatalf("delete status %d", res.StatusCode)
	}
	e.get(t, "/api/printers/kitchen/jobs", &jobs)
	if len(jobs) != 0 {
		t.Fatalf("jobs left: %d", len(jobs))
	}
}

func TestHostHeaderCheck(t *testing.T) {
	e := newEnv(t)
	cases := map[string]int{
		"localhost:8080":      http.StatusOK,
		"app.localhost":       http.StatusOK,
		"127.0.0.1:8080":      http.StatusOK,
		"[::1]:8080":          http.StatusOK,
		"192.168.1.20:8080":   http.StatusOK,
		"printersim:8080":     http.StatusOK,
		"PrinterSim":          http.StatusOK,
		"evil.example:8080":   http.StatusForbidden,
		"localhost.evil.test": http.StatusForbidden,
	}
	for host, want := range cases {
		req, err := http.NewRequest(http.MethodGet, e.srv.URL+"/api/printers", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != want {
			t.Errorf("Host %q: got %d, want %d", host, res.StatusCode, want)
		}
	}
}
