package observability

import "sync"

const defaultSubscriberBuffer = 32

// Event is an observability event delivered to subscribers.
type Event struct {
	Name string
	Data any
}

// EventBus publishes events to in-process subscribers.
type EventBus interface {
	Publish(event Event)
	Subscribe() <-chan Event
	Unsubscribe(ch <-chan Event)
}

// InProcessEventBus is a non-blocking in-process EventBus.
type InProcessEventBus struct {
	mu   sync.RWMutex
	subs map[<-chan Event]chan Event
}

// NewEventBus creates an in-process event bus.
func NewEventBus() *InProcessEventBus {
	return &InProcessEventBus{subs: make(map[<-chan Event]chan Event)}
}

// Publish delivers event to all subscribers without blocking.
// Events are dropped for a subscriber whose buffer is full.
func (b *InProcessEventBus) Publish(event Event) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	for _, ch := range b.subs {
		select {
		case ch <- event:
		default:
		}
	}
}

// Subscribe returns a buffered receive channel for events.
func (b *InProcessEventBus) Subscribe() <-chan Event {
	ch := make(chan Event, defaultSubscriberBuffer)
	b.mu.Lock()
	if b.subs == nil {
		b.subs = make(map[<-chan Event]chan Event)
	}
	b.subs[ch] = ch
	b.mu.Unlock()
	return ch
}

// Unsubscribe removes and closes a subscriber channel.
func (b *InProcessEventBus) Unsubscribe(ch <-chan Event) {
	b.mu.Lock()
	if sub, ok := b.subs[ch]; ok {
		delete(b.subs, ch)
		close(sub)
	}
	b.mu.Unlock()
}

var _ EventBus = (*InProcessEventBus)(nil)
