package web

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/render"
)

func TestPrintTestTicket(t *testing.T) {
	e := newEnv(t)
	if res := e.do(t, "POST", "/api/printers/kitchen/test-ticket", ""); res.StatusCode != http.StatusAccepted {
		t.Fatalf("status %d", res.StatusCode)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	jobs, err := e.store.Wait(ctx, "kitchen", 1)
	if err != nil {
		t.Fatal(err)
	}
	if j := jobs[0]; j.Status != "printed" || j.EndReason != "eof" || len(j.Warnings) != 0 {
		t.Fatalf("job %+v", j)
	}
	if res := e.do(t, "POST", "/api/printers/nope/test-ticket", ""); res.StatusCode != http.StatusNotFound {
		t.Fatalf("unknown printer: status %d", res.StatusCode)
	}
}

func TestPrintTestTicketRefused(t *testing.T) {
	e := newEnv(t)
	e.do(t, "PATCH", "/api/printers/kitchen", `{"failure":{"mode":"refuse"}}`)
	res := e.do(t, "POST", "/api/printers/kitchen/test-ticket", "")
	var body map[string]string
	json.NewDecoder(res.Body).Decode(&body)
	if res.StatusCode != http.StatusBadGateway || body["error"] == "" {
		t.Fatalf("status %d, body %v", res.StatusCode, body)
	}
}

func TestPrintTestTicketRejectsOtherSites(t *testing.T) {
	e := newEnv(t)
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/printers/kitchen/test-ticket", nil)
	req.Header.Set("Origin", "https://evil.example")
	req.Header.Set("Sec-Fetch-Site", "cross-site")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()
	if res.StatusCode != http.StatusForbidden {
		t.Fatalf("status %d, want 403", res.StatusCode)
	}
}

func TestTestTicketFitsThePaper(t *testing.T) {
	for _, mm := range []int{58, 80} {
		ops := escpos.Decode(testTicket("kitchen", mm))
		for _, op := range ops {
			if op.Warning != "" {
				t.Errorf("%d mm: %s", mm, op.Warning)
			}
		}
		if _, w := render.Image(ops, mm); len(w) != 0 {
			t.Errorf("%d mm: render warnings %v", mm, w)
		}
		text := render.Text(ops, mm)
		cols := render.Dots(mm) / 12
		for _, line := range strings.Split(text, "\n") {
			if strings.HasPrefix(line, "TOTAL") && !strings.HasSuffix(line, "26.10") {
				t.Errorf("%d mm: total split: %q", mm, line)
			}
			if !strings.Contains(line, "[") && len([]rune(line)) > cols {
				t.Errorf("%d mm: line wider than %d columns: %q", mm, cols, line)
			}
		}
		for _, want := range []string{"kitchen", "TOTAL", "ñ", "€", "[BARCODE", "[QR", "CUT"} {
			if !strings.Contains(text, want) {
				t.Errorf("%d mm: missing %q in\n%s", mm, want, text)
			}
		}
	}
}
