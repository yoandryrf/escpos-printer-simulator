package main

import (
	"fmt"
	"net"
	"strings"

	"github.com/yoandryrf/network-printer-simulator/internal/jobstore"
)

// consoleLine formats one finished job as a single log line.
func consoleLine(j jobstore.Job) string {
	kinds := make([]string, 0, len(j.Events))
	for _, e := range j.Events {
		kinds = append(kinds, e.Kind)
	}
	ev := strings.Join(kinds, ",")
	if ev == "" {
		ev = "-"
	}
	return fmt.Sprintf("%s %s %s %dB %dms %s %s warnings=%d events=%s",
		j.EndedAt.Local().Format("2006-01-02 15:04:05"), j.Printer, j.Client, j.Bytes, j.DurationMs,
		j.Status, j.EndReason, len(j.Warnings), ev)
}

// indent prefixes every line of s with "  | " so renders stand out from log lines.
func indent(s string) string {
	if s == "" {
		return ""
	}
	return "  | " + strings.ReplaceAll(strings.TrimRight(s, "\n"), "\n", "\n  | ") + "\n"
}

// displayAddr turns a wildcard listen address into one a browser can open.
func displayAddr(addr string) string {
	host, port, err := net.SplitHostPort(addr)
	if err != nil || host == "" || host == "::" || host == "0.0.0.0" {
		return "localhost:" + port
	}
	return addr
}
