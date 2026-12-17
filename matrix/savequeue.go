package matrix

import "sync"

// saveQueue runs one save at a time. A waiting snapshot can be replaced by a
// newer one because each snapshot contains the entire value being saved.
type saveQueue[T any] struct {
	mu      sync.Mutex
	running bool
	next    *T
}

func (q *saveQueue[T]) put(snapshot T, save func(T)) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.running {
		q.next = &snapshot
		return
	}
	q.running = true
	go func() {
		for {
			save(snapshot)
			q.mu.Lock()
			if q.next == nil {
				q.running = false
				q.mu.Unlock()
				return
			}
			snapshot, q.next = *q.next, nil
			q.mu.Unlock()
		}
	}()
}
