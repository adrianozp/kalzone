package remediator

import (
	"context"
	"sync"
	"time"
)

type Queue struct {
	mu       sync.Mutex
	pending  chan Group
	active   map[string]bool
	finished map[string]time.Time
	quiet    time.Duration
	now      func() time.Time
}

func NewQueue(size int, quiet time.Duration, now func() time.Time) *Queue {
	return &Queue{
		pending: make(chan Group, size), active: map[string]bool{}, finished: map[string]time.Time{},
		quiet: quiet, now: now,
	}
}

func (q *Queue) Offer(g Group) bool {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.active[g.Key] || q.recent(g.Key) {
		return false
	}
	select {
	case q.pending <- g:
		q.active[g.Key] = true
		return true
	default:
		return false
	}
}

func (q *Queue) Work(ctx context.Context, handle func(context.Context, Group)) {
	for ctx.Err() == nil {
		select {
		case <-ctx.Done():
		case g := <-q.pending:
			handle(ctx, g)
			q.done(g.Key)
		}
	}
}

func (q *Queue) recent(key string) bool {
	at, ok := q.finished[key]
	return ok && q.now().Sub(at) < q.quiet
}

func (q *Queue) done(key string) {
	q.mu.Lock()
	defer q.mu.Unlock()
	delete(q.active, key)
	q.finished[key] = q.now()
	for k, at := range q.finished {
		if q.now().Sub(at) >= q.quiet {
			delete(q.finished, k)
		}
	}
}
