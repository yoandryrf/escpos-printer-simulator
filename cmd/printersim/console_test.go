package main

import (
	"testing"
	"time"

	"github.com/yoandryrf/network-printer-simulator/internal/jobstore"
)

func TestConsoleLine(t *testing.T) {
	j := jobstore.Job{Printer: "kitchen", Client: "192.168.1.20:51544", Bytes: 3965, DurationMs: 120,
		Status: jobstore.StatusPrinted, EndReason: "eof", EndedAt: time.Date(2026, 10, 6, 14, 3, 11, 0, time.Local),
		Warnings: []string{"w"}, Events: []jobstore.Event{{Kind: "drawer_kick"}, {Kind: "cut"}}}
	want := "2026-10-06 14:03:11 kitchen 192.168.1.20:51544 3965B 120ms printed eof warnings=1 events=drawer_kick,cut"
	if got := consoleLine(j); got != want {
		t.Fatalf("\n got %q\nwant %q", got, want)
	}
}
