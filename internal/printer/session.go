package printer

import (
	"errors"
	"fmt"
	"io"
	"net"
	"sync"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

// Warnings and events kept per job; the rest is counted in one extra warning.
const (
	maxWarnings = 100
	maxEvents   = 100
)

// A job that passes either limit is cut and stored as aborted with end reason too_large, so one
// connection cannot fill memory or disk. Real receipts are a few KB to a few hundred KB. Like a real
// printer, the connection stays open: the rest is read and dropped until the sender closes.
const (
	maxJobBytes = 2 << 20
	maxJobOps   = 50_000
)

// session is the active connection. Writes are serialized because ASB can be sent from Patch.
type session struct {
	conn net.Conn
	wmu  sync.Mutex
}

// write sends b with a short deadline; errors are ignored, as on a real printer.
func (s *session) write(b []byte) {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	s.conn.SetWriteDeadline(time.Now().Add(2 * time.Second))
	s.conn.Write(b)
}

// setSession records the active connection (nil when none).
func (p *Printer) setSession(s *session) {
	p.mu.Lock()
	p.sess = s
	p.mu.Unlock()
}

// handle reads one connection as one job, answering status queries as data arrives and
// applying the current failure mode. Connections that send no bytes are not stored.
func (p *Printer) handle(conn net.Conn) {
	defer conn.Close()
	sess := &session{conn: conn}
	p.setSession(sess)
	defer p.endSession()
	if !p.beforeRead(conn) {
		return
	}

	start := time.Now()
	job := jobstore.Job{ID: p.store.NewID(p.cfg.Name, start), Printer: p.cfg.Name, Client: conn.RemoteAddr().String(),
		StartedAt: start, Status: jobstore.StatusReceiving}
	dec := escpos.NewDecoderWith(p.logos)
	var raw []byte
	var ops []escpos.Op
	buf := make([]byte, 4096)
	reason := ""
	tooLarge := false
	for reason == "" {
		f := p.Failure()
		chunk := buf
		if f.Mode == "slow" {
			chunk = buf[:min(len(buf), max(1, f.BytesPerSec/10))]
		}
		conn.SetReadDeadline(time.Now().Add(p.idle()))
		n, err := conn.Read(chunk)
		if f.Mode == "drop" && len(raw)+n >= f.AfterBytes {
			n, err, reason = max(0, f.AfterBytes-len(raw)), nil, "drop"
		}
		read := n
		if tooLarge {
			n = 0
		} else if len(raw)+n > maxJobBytes {
			n, tooLarge = maxJobBytes-len(raw), true
		}
		if n > 0 {
			if len(raw) == 0 {
				p.bus.Publish(events.Event{Type: "job.started", Data: job})
			}
			raw = append(raw, chunk[:n]...)
			for _, op := range dec.Feed(chunk[:n]) {
				p.realtime(sess, op)
				ops = append(ops, op)
			}
			if len(ops) >= maxJobOps {
				ops, tooLarge = ops[:maxJobOps], true
			}
		}
		if reason == "" && err != nil {
			reason = endReason(err)
		}
		if reason == "" && f.Mode == "slow" && read > 0 && !p.sleep(time.Duration(read)*time.Second/time.Duration(f.BytesPerSec)) {
			reason = "closed"
		}
	}
	if tooLarge && reason != "drop" {
		reason = "too_large"
	}
	if reason == "drop" {
		reset(conn)
	}
	if len(raw) == 0 {
		p.log.Debug("connection without data", "client", job.Client)
		return
	}
	ops = append(ops, dec.Close()...)
	job.Logos = dec.UsedLogos()
	if logos, changed := dec.Logos(); changed {
		p.logos = logos
		if err := p.store.SavePrinterLogos(p.cfg.Name, logos); err != nil {
			p.log.Error("save logos", "err", err)
		}
	}
	p.finish(job, raw, ops, reason)
}

// beforeRead applies hang, delay and slow setup before the first read.
// It returns false if the printer closed while waiting.
func (p *Printer) beforeRead(conn net.Conn) bool {
	f := p.Failure()
	tc, isTCP := conn.(*net.TCPConn)
	switch f.Mode {
	case "hang":
		if isTCP {
			tc.SetReadBuffer(1024)
		}
		return p.waitWhileMode("hang")
	case "slow":
		if isTCP {
			tc.SetReadBuffer(1024)
		}
	case "delay":
		return p.sleep(time.Duration(f.Ms) * time.Millisecond)
	}
	return true
}

// endSession clears the active connection and its GS a setting, so ASB never reaches a client that did not ask for it.
func (p *Printer) endSession() {
	p.mu.Lock()
	p.sess = nil
	p.asbMask = 0
	p.mu.Unlock()
}

// realtime answers status queries and applies ASB / recovery requests as soon as they are decoded.
// GS I, GS r and ESC v are not real-time commands: like a real printer, they get no answer while offline.
func (p *Printer) realtime(s *session, op escpos.Op) {
	switch op.Kind {
	case escpos.KindStatusQuery:
		st := p.State()
		var reply []byte
		var ok bool
		switch op.Query.Kind {
		case "dle_eot":
			reply, ok = eotStatus(st, op.Query.N)
		case "gs_r":
			reply, ok = gsrStatus(st, op.Query.N)
		case "esc_v":
			reply, ok = gsrStatus(st, 1)
		case "gs_i":
			reply, ok = identity(p.cfg.Identity, op.Query.N)
		}
		if ok && (op.Query.Kind == "dle_eot" || !st.Offline()) {
			s.write(reply)
		}
	case escpos.KindASB:
		p.mu.Lock()
		p.asbMask = op.N
		p.mu.Unlock()
		if op.N != 0 {
			s.write(asbStatus(p.State()))
		}
	case escpos.KindRealtime:
		if (op.N == 1 || op.N == 2) && p.State().Error == "recoverable" {
			none := "none"
			p.setState(StatePatch{Error: &none})
			p.publish()
		}
	}
}

// endReason maps a read error to eof, idle_timeout or reset.
func endReason(err error) string {
	var ne net.Error
	switch {
	case errors.Is(err, io.EOF):
		return "eof"
	case errors.As(err, &ne) && ne.Timeout():
		return "idle_timeout"
	default:
		return "reset"
	}
}

// finish fills end metadata, events and warnings, decides held/printed/aborted and saves the job.
func (p *Printer) finish(job jobstore.Job, raw []byte, ops []escpos.Op, reason string) {
	job.EndedAt = time.Now()
	job.DurationMs = job.EndedAt.Sub(job.StartedAt).Milliseconds()
	job.Bytes = len(raw)
	job.EndReason = reason
	extra, extraEvents := 0, 0
	for _, op := range ops {
		if op.Warning != "" {
			if len(job.Warnings) < maxWarnings {
				job.Warnings = append(job.Warnings, fmt.Sprintf("@%d %s", op.Offset, op.Warning))
			} else {
				extra++
			}
		}
		var ev *jobstore.Event
		switch op.Kind {
		case escpos.KindDrawerKick:
			ev = &jobstore.Event{Kind: "drawer_kick", Detail: fmt.Sprintf("pin %d", op.Kick.Pin), Offset: op.Offset}
		case escpos.KindBeep:
			ev = &jobstore.Event{Kind: "beep", Detail: fmt.Sprintf("x%d", op.Beep.Times), Offset: op.Offset}
		case escpos.KindCut:
			detail := "full"
			if op.Cut.Partial {
				detail = "partial"
			}
			ev = &jobstore.Event{Kind: "cut", Detail: detail, Offset: op.Offset}
		}
		if ev != nil {
			if len(job.Events) < maxEvents {
				job.Events = append(job.Events, *ev)
			} else {
				extraEvents++
			}
		}
	}
	if extra > 0 {
		job.Warnings = append(job.Warnings, fmt.Sprintf("... and %d more warnings", extra))
	}
	if extraEvents > 0 {
		job.Warnings = append(job.Warnings, fmt.Sprintf("... and %d more events", extraEvents))
	}
	switch {
	case reason == "drop" || reason == "too_large":
		job.Status = jobstore.StatusAborted
	case p.State().Offline():
		job.Status = jobstore.StatusHeld
	default:
		job.Status = jobstore.StatusPrinted
	}
	if err := p.store.Save(job, raw); err != nil {
		p.log.Error("save job", "id", job.ID, "err", err)
	}
}
