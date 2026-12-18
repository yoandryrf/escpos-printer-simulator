package events

import "testing"

func TestPublishReachesSubscribers(t *testing.T) {
	b := New()
	ch, cancel := b.Subscribe()
	defer cancel()
	b.Publish(Event{Type: "x", Data: 1})
	ev := <-ch
	if ev.Type != "x" || ev.Data != 1 {
		t.Fatalf("got %+v", ev)
	}
}

func TestCancelClosesChannel(t *testing.T) {
	b := New()
	ch, cancel := b.Subscribe()
	cancel()
	cancel()
	if _, ok := <-ch; ok {
		t.Fatal("channel not closed")
	}
	b.Publish(Event{Type: "after"})
}
