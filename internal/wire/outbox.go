package wire

import "sync"

// Outbox keeps button and wheel events in order while allowing a newer
// absolute position to replace the previous consecutive move.
type Outbox struct {
	mu         sync.Mutex
	queue      [128]Message
	head, size int
	ready      chan struct{}
}

func NewOutbox() *Outbox {
	return &Outbox{ready: make(chan struct{}, 1)}
}

func (q *Outbox) signal() {
	select {
	case q.ready <- struct{}{}:
	default:
	}
}

func (q *Outbox) Offer(message Message) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if message.Kind == Move && q.size > 0 {
		last := (q.head + q.size - 1) % len(q.queue)
		if q.queue[last].Kind == Move {
			q.queue[last] = message
			return true
		}
	}
	if q.size == len(q.queue) {
		return false
	}
	q.queue[(q.head+q.size)%len(q.queue)] = message
	q.size++
	q.signal()
	return true
}

func (q *Outbox) take() Message {
	q.mu.Lock()
	defer q.mu.Unlock()
	message := q.queue[q.head]
	q.head = (q.head + 1) % len(q.queue)
	q.size--
	if q.size > 0 {
		q.signal()
	}
	return message
}
