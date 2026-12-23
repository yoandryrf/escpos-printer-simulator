// Package web serves the UI, the REST control API and the live event stream.
package web

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
	"github.com/yoandryrf/escpos-printer-simulator/internal/printer"
	"github.com/yoandryrf/escpos-printer-simulator/internal/render"
)

//go:embed static
var staticFiles embed.FS

// Server is the HTTP handler for the UI, API and SSE.
type Server struct {
	store    *jobstore.Store
	bus      *events.Bus
	order    []*printer.Printer
	printers map[string]*printer.Printer
	mux      *http.ServeMux
	hosts    map[string]bool
}

// New builds the handler for the given printers. allowedHosts are extra host names, besides IP
// addresses and localhost, that requests may use in their Host header.
func New(store *jobstore.Store, bus *events.Bus, printers []*printer.Printer, allowedHosts []string) *Server {
	s := &Server{store: store, bus: bus, order: printers, printers: map[string]*printer.Printer{}, mux: http.NewServeMux(),
		hosts: map[string]bool{}}
	for _, h := range allowedHosts {
		s.hosts[strings.ToLower(h)] = true
	}
	for _, p := range printers {
		s.printers[p.Name()] = p
	}
	static, err := fs.Sub(staticFiles, "static")
	if err != nil {
		panic(err)
	}
	s.mux.Handle("GET /", http.FileServerFS(static))
	s.mux.HandleFunc("GET /api/printers", s.listPrinters)
	s.mux.HandleFunc("GET /api/printers/{name}/jobs", s.listJobs)
	s.mux.HandleFunc("GET /api/jobs", s.searchJobs)
	s.mux.HandleFunc("GET /api/jobs/{id}", s.getJob)
	s.mux.HandleFunc("GET /api/jobs/{id}/raw", s.rawJob)
	s.mux.HandleFunc("GET /api/jobs/{id}/png", s.pngJob)
	s.mux.HandleFunc("GET /api/events", s.events)
	s.mux.HandleFunc("PATCH /api/printers/{name}", s.patchPrinter)
	s.mux.HandleFunc("DELETE /api/printers/{name}/jobs", s.deleteJobs)
	s.mux.HandleFunc("POST /api/printers/{name}/test-ticket", sameSite(s.printTestTicket))
	s.mux.HandleFunc("POST /api/printers/{name}/print", sameSite(s.printFile))
	s.mux.HandleFunc("POST /api/jobs/{id}/print", sameSite(s.reprintJob))
	s.mux.HandleFunc("GET /api/printers/{name}/jobs/wait", s.waitJobs)
	return s
}

// ServeHTTP answers only requests whose Host is an IP address, localhost or an allowed name,
// so a web page cannot reach the API through DNS rebinding.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if !s.hostAllowed(r.Host) {
		writeError(w, http.StatusForbidden, "host not allowed; start printersim with --allowed-hosts "+r.Host)
		return
	}
	s.mux.ServeHTTP(w, r)
}

// hostAllowed reports whether the Host header (with or without port) may use the UI and API.
func (s *Server) hostAllowed(hostport string) bool {
	host := hostport
	if h, _, err := net.SplitHostPort(hostport); err == nil {
		host = h
	}
	host = strings.ToLower(strings.Trim(host, "[]"))
	return net.ParseIP(host) != nil || host == "localhost" || strings.HasSuffix(host, ".localhost") || s.hosts[host]
}

// writeJSON writes v as JSON with the given status code.
func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	json.NewEncoder(w).Encode(v)
}

// writeError writes {"error": msg}.
func writeError(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

// printer resolves {name} or writes 404.
func (s *Server) printer(w http.ResponseWriter, r *http.Request) (*printer.Printer, bool) {
	name := r.PathValue("name")
	p, ok := s.printers[name]
	if !ok {
		writeError(w, http.StatusNotFound, "unknown printer "+name)
	}
	return p, ok
}

// width returns the paper width of the printer that produced a job (80 if it is no longer configured).
func (s *Server) width(printerName string) int {
	if p, ok := s.printers[printerName]; ok {
		return p.Width()
	}
	return 80
}

// previewWidth returns the paper width to draw a job at: ?width=58|80, or its printer's width without it.
// It writes 400 for any other value.
func (s *Server) previewWidth(w http.ResponseWriter, r *http.Request, j jobstore.Job) (int, bool) {
	switch v := r.URL.Query().Get("width"); v {
	case "":
		return s.width(j.Printer), true
	case "58":
		return 58, true
	case "80":
		return 80, true
	default:
		writeError(w, http.StatusBadRequest, fmt.Sprintf("width %q: want 58 or 80", v))
		return 0, false
	}
}

// listPrinters handles GET /api/printers.
func (s *Server) listPrinters(w http.ResponseWriter, r *http.Request) {
	out := make([]printer.Info, 0, len(s.order))
	for _, p := range s.order {
		out = append(out, p.Info())
	}
	writeJSON(w, http.StatusOK, out)
}

// listJobs handles GET /api/printers/{name}/jobs?limit=N (default 100).
func (s *Server) listJobs(w http.ResponseWriter, r *http.Request) {
	p, ok := s.printer(w, r)
	if !ok {
		return
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil || limit <= 0 {
		limit = 100
	}
	writeJSON(w, http.StatusOK, s.store.List(p.Name(), limit))
}

type jobDetail struct {
	jobstore.Job
	RawBase64      string      `json:"raw_base64"`
	Ops            []escpos.Op `json:"ops"`
	Text           string      `json:"text"`
	RenderWarnings []string    `json:"render_warnings,omitempty"`
}

// job resolves {id} and its raw bytes, or writes 404.
func (s *Server) job(w http.ResponseWriter, r *http.Request) (jobstore.Job, []byte, bool) {
	id := r.PathValue("id")
	j, ok := s.store.Get(id)
	if !ok {
		writeError(w, http.StatusNotFound, "unknown job "+id)
		return j, nil, false
	}
	raw, err := s.store.Raw(id)
	if err != nil {
		writeError(w, http.StatusNotFound, "job data missing: "+err.Error())
		return j, nil, false
	}
	return j, raw, true
}

// getJob handles GET /api/jobs/{id}?width=58|80 (default: the printer's width).
func (s *Server) getJob(w http.ResponseWriter, r *http.Request) {
	j, raw, ok := s.job(w, r)
	if !ok {
		return
	}
	width, ok := s.previewWidth(w, r, j)
	if !ok {
		return
	}
	ops, err := s.store.Ops(j.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, warnings := render.Image(ops, width)
	writeJSON(w, http.StatusOK, jobDetail{Job: j, RawBase64: base64.StdEncoding.EncodeToString(raw), Ops: ops,
		Text: render.Text(ops, width), RenderWarnings: warnings})
}

// rawJob handles GET /api/jobs/{id}/raw.
func (s *Server) rawJob(w http.ResponseWriter, r *http.Request) {
	j, raw, ok := s.job(w, r)
	if !ok {
		return
	}
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", fmt.Sprintf("attachment; filename=%q", j.ID+".bin"))
	w.Write(raw)
}

// pngJob handles GET /api/jobs/{id}/png?width=58|80 (default: the printer's width).
func (s *Server) pngJob(w http.ResponseWriter, r *http.Request) {
	j, _, ok := s.job(w, r)
	if !ok {
		return
	}
	width, ok := s.previewWidth(w, r, j)
	if !ok {
		return
	}
	ops, err := s.store.Ops(j.ID)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	png, _, err := render.PNG(ops, width)
	if err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "private, max-age=3600")
	w.Write(png)
}

// events handles GET /api/events as a Server-Sent Events stream with a 15 s keep-alive.
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	fl, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	ch, cancel := s.bus.Subscribe()
	defer cancel()
	fmt.Fprint(w, ": connected\n\n")
	fl.Flush()
	tick := time.NewTicker(15 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case ev, ok := <-ch:
			if !ok {
				return
			}
			data, _ := json.Marshal(ev.Data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, data)
			fl.Flush()
		case <-tick.C:
			fmt.Fprint(w, ": ping\n\n")
			fl.Flush()
		}
	}
}

// patchPrinter handles PATCH /api/printers/{name}.
func (s *Server) patchPrinter(w http.ResponseWriter, r *http.Request) {
	p, ok := s.printer(w, r)
	if !ok {
		return
	}
	var pt printer.Patch
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	if err := dec.Decode(&pt); err != nil {
		writeError(w, http.StatusBadRequest, "bad JSON: "+err.Error())
		return
	}
	info, err := p.Patch(pt)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

// deleteJobs handles DELETE /api/printers/{name}/jobs.
func (s *Server) deleteJobs(w http.ResponseWriter, r *http.Request) {
	p, ok := s.printer(w, r)
	if !ok {
		return
	}
	if err := s.store.Delete(p.Name()); err != nil {
		writeError(w, http.StatusInternalServerError, err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// waitJobs handles GET /api/printers/{name}/jobs/wait?count=N&timeout=S.
func (s *Server) waitJobs(w http.ResponseWriter, r *http.Request) {
	p, ok := s.printer(w, r)
	if !ok {
		return
	}
	q := r.URL.Query()
	count, err := strconv.Atoi(q.Get("count"))
	if err != nil || count < 1 {
		count = 1
	}
	secs, err := strconv.ParseFloat(q.Get("timeout"), 64)
	if err != nil || secs <= 0 {
		secs = 10
	}
	secs = min(secs, 300)
	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(secs*float64(time.Second)))
	defer cancel()
	jobs, err := s.store.Wait(ctx, p.Name(), count)
	if err != nil {
		writeJSON(w, http.StatusRequestTimeout, map[string]any{"error": fmt.Sprintf("timeout: %d of %d jobs", len(jobs), count), "jobs": jobs})
		return
	}
	writeJSON(w, http.StatusOK, jobs)
}
