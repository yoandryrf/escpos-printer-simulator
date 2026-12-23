package web

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

func TestSearchJobs(t *testing.T) {
	e := newEnv(t)
	cafe := e.printJob(t, "\x1bt\x10Caf\xe9 solo\nTOTAL      3.50\n")
	tea := e.printJob(t, "Tea\nTOTAL      2.20\n")
	for q, want := range map[string][]string{
		"cafe":       {cafe.ID},
		"CAFÉ SOLO":  {cafe.ID},
		"total 2.20": {tea.ID},
		"total":      {tea.ID, cafe.ID},
		"solo total": {cafe.ID},
		"coffee":     {},
		"  ":         {},
	} {
		var jobs []jobstore.Job
		res := e.get(t, "/api/jobs?q="+url.QueryEscape(q), &jobs)
		if res.StatusCode != http.StatusOK || jobs == nil || len(jobs) != len(want) {
			t.Errorf("%q: status %d, jobs %v, want %v", q, res.StatusCode, jobs, want)
			continue
		}
		for i := range want {
			if jobs[i].ID != want[i] {
				t.Errorf("%q: job %d is %s, want %s", q, i, jobs[i].ID, want[i])
			}
		}
	}
}
