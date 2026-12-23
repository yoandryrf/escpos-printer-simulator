// Package printer emulates one network ESC/POS printer: TCP listener, job queue, status and failure modes.
package printer

import (
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/yoandryrf/escpos-printer-simulator/internal/config"
	"github.com/yoandryrf/escpos-printer-simulator/internal/escpos"
	"github.com/yoandryrf/escpos-printer-simulator/internal/events"
	"github.com/yoandryrf/escpos-printer-simulator/internal/jobstore"
)

const maxQueue = 64

// Info is the JSON view of a printer for the API and UI.
type Info struct {
	Name          string  `json:"name"`
	Addr          string  `json:"addr"`
	Width         int     `json:"width"`
	Listening     bool    `json:"listening"`
	BusyPolicy    string  `json:"busy_policy"`
	IdleTimeoutMs int64   `json:"idle_timeout_ms"`
	Queue         int     `json:"queue"`
	State         State   `json:"state"`
	Failure       Failure `json:"failure"`
	FirewallHint  string  `json:"firewall_hint,omitempty"`
}

// Printer is one virtual printer. Create with New, then Start.
type Printer struct {
	cfg   config.Printer
	store *jobstore.Store
	bus   *events.Bus
	log   *slog.Logger

	mu          sync.Mutex
	ln          net.Listener
	busyPolicy  string
	idleTimeout time.Duration
	sess        *session
	state       State
	asbMask     int
	failure     Failure
	changed     chan struct{}

	logos escpos.Logos // non-volatile memory; only the job worker uses it once started

	queue   chan net.Conn
	pending atomic.Int32
	done    chan struct{}
	wg      sync.WaitGroup
}

// New returns a stopped printer.
func New(cfg config.Printer, store *jobstore.Store, bus *events.Bus, log *slog.Logger) *Printer {
	return &Printer{
		cfg: cfg, store: store, bus: bus, log: log.With("printer", cfg.Name),
		busyPolicy: cfg.BusyPolicy, idleTimeout: cfg.IdleTimeout, state: State{Online: true, Error: "none"},
		failure: Failure{Mode: "none"}, changed: make(chan struct{}),
		queue: make(chan net.Conn, maxQueue), done: make(chan struct{}),
	}
}

func (p *Printer) Name() string { return p.cfg.Name }
func (p *Printer) Width() int   { return p.cfg.Width }

// Start loads the stored logos, opens the listener and starts the accept loop and the single job worker.
func (p *Printer) Start() error {
	logos, err := p.store.PrinterLogos(p.cfg.Name)
	if err != nil {
		p.log.Warn("stored logos ignored", "err", err)
	}
	p.logos = logos
	if err := p.listen(); err != nil {
		return err
	}
	p.wg.Add(1)
	go p.work()
	return nil
}

// listen opens the TCP listener if it is not open. A configured port 0 is pinned to the
// port the OS picked, so later re-listens (after refuse/blackhole) reuse it.
func (p *Printer) listen() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.ln != nil {
		return nil
	}
	ln, err := net.Listen("tcp", net.JoinHostPort(p.cfg.Bind, strconv.Itoa(p.cfg.Port)))
	if err != nil {
		return fmt.Errorf("printer %s: %w", p.cfg.Name, err)
	}
	p.ln = ln
	p.cfg.Port = ln.Addr().(*net.TCPAddr).Port
	p.wg.Add(1)
	go p.accept(ln)
	return nil
}

// stopListening closes the listener so new connections are refused.
func (p *Printer) stopListening() {
	p.mu.Lock()
	ln := p.ln
	p.ln = nil
	p.mu.Unlock()
	if ln != nil {
		ln.Close()
	}
}

// Addr returns bind:port of the printer.
func (p *Printer) Addr() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return net.JoinHostPort(p.cfg.Bind, strconv.Itoa(p.cfg.Port))
}

// accept queues incoming connections, or resets them when the busy policy or queue size says so.
func (p *Printer) accept(ln net.Listener) {
	defer p.wg.Done()
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		p.mu.Lock()
		policy := p.busyPolicy
		p.mu.Unlock()
		if policy == "refuse" && p.pending.Load() > 0 {
			reset(conn)
			continue
		}
		p.pending.Add(1)
		select {
		case p.queue <- conn:
		default:
			p.pending.Add(-1)
			reset(conn)
		}
	}
}

// work processes queued connections one at a time, like a real printer.
func (p *Printer) work() {
	defer p.wg.Done()
	for {
		select {
		case <-p.done:
			return
		case conn := <-p.queue:
			p.handle(conn)
			p.pending.Add(-1)
		}
	}
}

// Close stops listening, aborts the active job, waits for goroutines and closes queued connections.
func (p *Printer) Close() error {
	close(p.done)
	p.stopListening()
	p.mu.Lock()
	if p.sess != nil {
		p.sess.conn.Close()
	}
	p.mu.Unlock()
	p.wg.Wait()
	for {
		select {
		case c := <-p.queue:
			c.Close()
		default:
			return nil
		}
	}
}

// idle returns the current idle timeout.
func (p *Printer) idle() time.Duration {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.idleTimeout
}

// Info returns a snapshot for the API.
func (p *Printer) Info() Info {
	p.mu.Lock()
	defer p.mu.Unlock()
	info := Info{
		Name: p.cfg.Name, Addr: net.JoinHostPort(p.cfg.Bind, strconv.Itoa(p.cfg.Port)), Width: p.cfg.Width,
		Listening: p.ln != nil, BusyPolicy: p.busyPolicy, IdleTimeoutMs: p.idleTimeout.Milliseconds(),
		Queue: int(p.pending.Load()), State: p.state,
		Failure: p.failure,
	}
	if p.failure.Mode == "blackhole" {
		info.FirewallHint = firewallHint(hostOS, p.cfg.Bind, p.cfg.Port)
	}
	return info
}

// reset closes conn with RST instead of FIN so the client sees "connection reset".
func reset(conn net.Conn) {
	if tc, ok := conn.(*net.TCPConn); ok {
		tc.SetLinger(0)
	}
	conn.Close()
}

// Patch is a partial update from the API; nil fields stay unchanged.
type Patch struct {
	State       *StatePatch `json:"state,omitempty"`
	BusyPolicy  *string     `json:"busy_policy,omitempty"`
	IdleTimeout *string     `json:"idle_timeout,omitempty"`
	Failure     *Failure    `json:"failure,omitempty"`
}

// Patch validates the whole patch, applies it, publishes printer.updated and returns the new Info.
func (p *Printer) Patch(pt Patch) (Info, error) {
	var idle time.Duration
	if pt.BusyPolicy != nil && *pt.BusyPolicy != "queue" && *pt.BusyPolicy != "refuse" {
		return Info{}, fmt.Errorf("busy_policy %q: want queue or refuse", *pt.BusyPolicy)
	}
	if pt.IdleTimeout != nil {
		d, err := time.ParseDuration(*pt.IdleTimeout)
		if err != nil || d <= 0 {
			return Info{}, fmt.Errorf("idle_timeout %q: want a positive duration like 5s", *pt.IdleTimeout)
		}
		idle = d
	}
	if pt.State != nil {
		if err := pt.State.validate(); err != nil {
			return Info{}, err
		}
	}
	if pt.Failure != nil {
		if err := pt.Failure.validate(); err != nil {
			return Info{}, err
		}
	}
	p.mu.Lock()
	if pt.BusyPolicy != nil {
		p.busyPolicy = *pt.BusyPolicy
	}
	if pt.IdleTimeout != nil {
		p.idleTimeout = idle
	}
	p.mu.Unlock()
	if pt.State != nil {
		p.setState(*pt.State)
	}
	if pt.Failure != nil {
		if err := p.setFailure(*pt.Failure); err != nil {
			return Info{}, err
		}
	}
	p.publish()
	return p.Info(), nil
}

// State returns the current printer state.
func (p *Printer) State() State {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.state
}

// setState applies sp, sends ASB if enabled and covered, and releases held jobs when the printer comes back.
func (p *Printer) setState(sp StatePatch) {
	p.mu.Lock()
	old := p.state
	p.state = old.apply(sp)
	now, mask, sess := p.state, p.asbMask, p.sess
	p.mu.Unlock()
	if sess != nil && asbChanged(old, now, mask) {
		sess.write(asbStatus(now))
	}
	if old.Offline() && !now.Offline() {
		p.store.MarkPrinted(p.cfg.Name)
	}
}

// publish announces the current Info on the bus.
func (p *Printer) publish() {
	p.bus.Publish(events.Event{Type: "printer.updated", Data: p.Info()})
}

// Failure returns the current failure mode.
func (p *Printer) Failure() Failure {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.failure
}

// setFailure switches the failure mode, wakes a hanging session and opens or closes the listener.
func (p *Printer) setFailure(f Failure) error {
	if f.Mode == "" {
		f.Mode = "none"
	}
	p.mu.Lock()
	p.failure = f
	close(p.changed)
	p.changed = make(chan struct{})
	p.mu.Unlock()
	if f.Mode == "refuse" || f.Mode == "blackhole" {
		p.stopListening()
		return nil
	}
	return p.listen()
}

// waitWhileMode blocks while the failure mode is mode. It returns false if the printer is closing.
func (p *Printer) waitWhileMode(mode string) bool {
	for {
		p.mu.Lock()
		cur, ch := p.failure.Mode, p.changed
		p.mu.Unlock()
		if cur != mode {
			return true
		}
		select {
		case <-ch:
		case <-p.done:
			return false
		}
	}
}

// sleep waits d or until the printer closes; it returns false if closing.
func (p *Printer) sleep(d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-p.done:
		return false
	}
}
