// Command printersim runs one or more virtual ESC/POS network printers with a web UI and control API.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/yoandryrf/network-printer-simulator/internal/config"
	"github.com/yoandryrf/network-printer-simulator/internal/escpos"
	"github.com/yoandryrf/network-printer-simulator/internal/events"
	"github.com/yoandryrf/network-printer-simulator/internal/jobstore"
	"github.com/yoandryrf/network-printer-simulator/internal/printer"
	rendertext "github.com/yoandryrf/network-printer-simulator/internal/render"
	"github.com/yoandryrf/network-printer-simulator/internal/web"
)

func main() {
	if err := run(os.Args[1:]); err != nil {
		fmt.Fprintln(os.Stderr, "printersim:", err)
		os.Exit(1)
	}
}

// run starts everything described by args and blocks until SIGINT/SIGTERM.
func run(args []string) error {
	cfg, err := config.Load(args)
	if err != nil {
		return err
	}
	var level slog.Level
	_ = level.UnmarshalText([]byte(cfg.LogLevel))
	log := slog.New(slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: level}))

	bus := events.New()
	store, err := jobstore.Open(cfg.JobsDir, jobstore.Retention{Count: cfg.Retention.Count, Age: cfg.Retention.Age}, bus)
	if err != nil {
		return err
	}
	var printers []*printer.Printer
	widths := map[string]int{}
	defer func() {
		for _, p := range printers {
			p.Close()
		}
	}()
	for _, pc := range cfg.Printers {
		p := printer.New(pc, store, bus, log)
		if err := p.Start(); err != nil {
			return err
		}
		printers = append(printers, p)
		widths[pc.Name] = pc.Width
		log.Info("printer listening", "printer", pc.Name, "addr", p.Addr(), "width_mm", pc.Width)
	}

	ln, err := net.Listen("tcp", cfg.HTTP)
	if err != nil {
		return fmt.Errorf("web UI: %w", err)
	}
	srv := &http.Server{Handler: web.New(store, bus, printers, cfg.AllowedHosts), ReadHeaderTimeout: 10 * time.Second}
	go srv.Serve(ln)
	log.Info("web UI", "url", "http://"+displayAddr(ln.Addr().String()))

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go printConsole(ctx, bus, store, cfg.ConsoleRender, widths)
	<-ctx.Done()
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	srv.Shutdown(shutdownCtx)
	return nil
}

// printConsole writes one line per finished job to stdout until ctx ends, plus a text render if render is set.
func printConsole(ctx context.Context, bus *events.Bus, store *jobstore.Store, render bool, widths map[string]int) {
	ch, cancel := bus.Subscribe()
	defer cancel()
	for {
		select {
		case <-ctx.Done():
			return
		case ev := <-ch:
			if j, ok := ev.Data.(jobstore.Job); ok && ev.Type == "job.finished" {
				fmt.Println(consoleLine(j))
				if render {
					if raw, err := store.Raw(j.ID); err == nil {
						fmt.Print(indent(rendertext.Text(escpos.Decode(raw), widths[j.Printer])))
					}
				}
			}
		}
	}
}
