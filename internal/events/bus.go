// Package events is an in-process publish/subscribe bus used for live UI and console updates.
package events

import "sync"

// Event is one notification. Type is e.g. "job.finished"; Data must be JSON-serializable.
type Event struct {
	Type string `json:"type"`
	Data any    `json:"data"`
}

// Bus fans events out to all subscribers. Slow subscribers miss events instead of blocking publishers.
type Bus struct {
	mu   sync.Mutex
	subs map[chan Event]struct{}
}

// New returns an empty Bus.
func New() *Bus { return &Bus{subs: map[chan Event]struct{}{}} }

// Publish delivers ev to every subscriber whose buffer has room.
func (b *Bus) Publish(ev Event) {
	b.mu.Lock()
	defer b.mu.Unlock()
	for ch := range b.subs {
		select {
		case ch <- ev:
		default:
		}
	}
}

// Subscribe returns a channel of future events and an idempotent cancel func that closes it.
func (b *Bus) Subscribe() (<-chan Event, func()) {
	ch := make(chan Event, 256)
	b.mu.Lock()
	b.subs[ch] = struct{}{}
	b.mu.Unlock()
	var once sync.Once
	return ch, func() {
		once.Do(func() {
			b.mu.Lock()
			delete(b.subs, ch)
			b.mu.Unlock()
			close(ch)
		})
	}
}
