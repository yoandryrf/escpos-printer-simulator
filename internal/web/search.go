package web

import (
	"net/http"
	"sort"
	"strings"
	"unicode"

	"golang.org/x/text/unicode/norm"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
	"github.com/yoandryrf/escpos-printer-simulator/internal/render"
)

// maxFound is the most jobs a search returns.
const maxFound = 100

// searchJobs handles GET /api/jobs?q=text: the newest jobs of every printer whose printed text contains q.
func (s *Server) searchJobs(w http.ResponseWriter, r *http.Request) {
	found := []jobstore.Job{}
	q := foldText(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusOK, found)
		return
	}
	var jobs []jobstore.Job
	for _, p := range s.order {
		jobs = append(jobs, s.store.List(p.Name(), 0)...)
	}
	sort.SliceStable(jobs, func(a, b int) bool { return jobs[a].StartedAt.After(jobs[b].StartedAt) })
	for _, j := range jobs {
		if r.Context().Err() != nil || len(found) == maxFound {
			break
		}
		raw, err := s.store.Raw(j.ID)
		if err != nil {
			continue // deleted meanwhile
		}
		if strings.Contains(foldText(render.Text(escpos.Decode(raw), s.width(j.Printer))), q) {
			found = append(found, j)
		}
	}
	writeJSON(w, http.StatusOK, found)
}

// foldText prepares text for comparing: lower case, no accents, and any run of spaces or line breaks as
// one space, so column padding and wrapped lines do not matter.
func foldText(s string) string {
	s = strings.Map(func(r rune) rune {
		if unicode.Is(unicode.Mn, r) {
			return -1
		}
		return unicode.ToLower(r)
	}, norm.NFD.String(s))
	return strings.Join(strings.Fields(s), " ")
}
