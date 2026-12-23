package web

import (
	"errors"
	"io"
	"net"
	"net/http"
	"time"
)

// maxPrintBytes is the largest file the API prints; printers cut longer jobs anyway.
const maxPrintBytes = 2 << 20

// crossOrigin blocks browser requests sent by other sites. The other write endpoints are safe without
// it because browsers ask permission before sending PATCH and DELETE, but not before a plain POST.
var crossOrigin = http.NewCrossOriginProtection()

// sameSite wraps a POST handler so pages of other sites cannot use it.
func sameSite(h http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if err := crossOrigin.Check(r); err != nil {
			writeError(w, http.StatusForbidden, err.Error())
			return
		}
		h(w, r)
	}
}

// printFile handles POST /api/printers/{name}/print: the body is the raw ESC/POS data to print.
func (s *Server) printFile(w http.ResponseWriter, r *http.Request) {
	p, ok := s.printer(w, r)
	if !ok {
		return
	}
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxPrintBytes))
	var tooLarge *http.MaxBytesError
	switch {
	case errors.As(err, &tooLarge):
		writeError(w, http.StatusRequestEntityTooLarge, "the file is larger than 2 MB")
	case err != nil:
		writeError(w, http.StatusBadRequest, err.Error())
	case len(data) == 0:
		writeError(w, http.StatusBadRequest, "the file is empty")
	default:
		writePrinted(w, p.Name(), sendTicket(p.Addr(), data))
	}
}

// reprintJob handles POST /api/jobs/{id}/print?printer=name: it prints a stored job again, on its own
// printer unless another one is named.
func (s *Server) reprintJob(w http.ResponseWriter, r *http.Request) {
	j, raw, ok := s.job(w, r)
	if !ok {
		return
	}
	name := r.URL.Query().Get("printer")
	if name == "" {
		name = j.Printer
	}
	p, ok := s.printers[name]
	if !ok {
		writeError(w, http.StatusNotFound, "unknown printer "+name)
		return
	}
	writePrinted(w, name, sendTicket(p.Addr(), raw))
}

// writePrinted answers 202 when the printer took the connection, or 502 with err.
func writePrinted(w http.ResponseWriter, printer string, err error) {
	if err != nil {
		writeError(w, http.StatusBadGateway, "could not print: "+err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, map[string]string{"printer": printer})
}

// sendTicket prints data through a printer's TCP port like any client, so its state, queue and failure
// modes apply. It returns once connected and sends in the background, because a slow or busy printer can
// take minutes. A printer bound to every address is reached through loopback, because Windows cannot
// connect to 0.0.0.0.
func sendTicket(addr string, data []byte) error {
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return err
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsUnspecified() {
		host = "127.0.0.1"
		if ip.To4() == nil {
			host = "::1"
		}
	}
	conn, err := net.DialTimeout("tcp", net.JoinHostPort(host, port), 3*time.Second)
	if err != nil {
		return err
	}
	conn.SetDeadline(time.Now().Add(5 * time.Minute))
	go func() {
		defer conn.Close()
		go func() {
			conn.Write(data)
			conn.(*net.TCPConn).CloseWrite()
		}()
		// Status replies must be read: closing with unread data resets the connection and loses the end of the job.
		io.Copy(io.Discard, conn)
	}()
	return nil
}
