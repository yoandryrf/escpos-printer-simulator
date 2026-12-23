package web

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

// waitJobs waits until kitchen has n jobs and returns them newest first.
func (e *env) waitJobs(t *testing.T, n int) []jobstore.Job {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jobs, err := e.store.Wait(ctx, "kitchen", n)
	if err != nil {
		t.Fatal(err)
	}
	return jobs
}

func TestPrintFile(t *testing.T) {
	e := newEnv(t)
	// Status queries get replies the sender must read, or closing would reset the connection.
	data := strings.Repeat("\x10\x04\x01line\n", 10000) + "last\n"
	if res := e.do(t, "POST", "/api/printers/kitchen/print", data); res.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d", res.StatusCode)
	}
	j := e.waitJobs(t, 1)[0]
	raw, err := e.store.Raw(j.ID)
	if err != nil || j.EndReason != "eof" || !bytes.Equal(raw, []byte(data)) {
		t.Fatalf("got %d of %d bytes, end %s, err %v", len(raw), len(data), j.EndReason, err)
	}
}

func TestPrintFileErrors(t *testing.T) {
	e := newEnv(t)
	for name, c := range map[string]struct {
		path, body string
		want       int
	}{
		"empty":     {"/api/printers/kitchen/print", "", http.StatusBadRequest},
		"too large": {"/api/printers/kitchen/print", strings.Repeat("x", maxPrintBytes+1), http.StatusRequestEntityTooLarge},
		"unknown":   {"/api/printers/nope/print", "x", http.StatusNotFound},
	} {
		res := e.do(t, "POST", c.path, c.body)
		var body map[string]string
		json.NewDecoder(res.Body).Decode(&body)
		if res.StatusCode != c.want || body["error"] == "" {
			t.Errorf("%s: status %d, want %d, body %v", name, res.StatusCode, c.want, body)
		}
	}
}

func TestPrintingRejectsOtherSites(t *testing.T) {
	e := newEnv(t)
	for _, path := range []string{"/api/printers/kitchen/test-ticket", "/api/printers/kitchen/print", "/api/jobs/x/print"} {
		req, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader("x"))
		req.Header.Set("Origin", "https://evil.example")
		req.Header.Set("Sec-Fetch-Site", "cross-site")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != http.StatusForbidden {
			t.Errorf("%s: status %d, want 403", path, res.StatusCode)
		}
	}
}

func TestReprintJob(t *testing.T) {
	e := newEnv(t)
	j := e.printJob(t, "again\n")
	for i, path := range []string{"/api/jobs/" + j.ID + "/print", "/api/jobs/" + j.ID + "/print?printer=kitchen"} {
		if res := e.do(t, "POST", path, ""); res.StatusCode != http.StatusAccepted {
			t.Fatalf("%s: status %d", path, res.StatusCode)
		}
		raw, err := e.store.Raw(e.waitJobs(t, i+2)[0].ID)
		if err != nil || string(raw) != "again\n" {
			t.Fatalf("reprinted %q, err %v", raw, err)
		}
	}
	for _, path := range []string{"/api/jobs/nope/print", "/api/jobs/" + j.ID + "/print?printer=nope"} {
		if res := e.do(t, "POST", path, ""); res.StatusCode != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, res.StatusCode)
		}
	}
}
