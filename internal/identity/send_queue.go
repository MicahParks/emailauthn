package identity

import (
	"context"
	"sync"
	"time"
)

const (
	sendWorkers   = 8
	sendQueueSize = 256
	sendTimeout   = 30 * time.Second
)

type sendQueue struct {
	room chan struct{}

	mu      sync.Mutex
	waiting []func()
	running int
	pending int
	idle    chan struct{}
}

func newSendQueue() *sendQueue {
	idle := make(chan struct{})
	close(idle)
	return &sendQueue{room: make(chan struct{}, sendQueueSize), idle: idle}
}

func (q *sendQueue) add(ctx context.Context, job func()) error {
	select {
	case q.room <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.pending == 0 {
		q.idle = make(chan struct{})
	}
	q.pending++
	q.waiting = append(q.waiting, job)
	if q.running < sendWorkers {
		q.running++
		go q.work()
	}
	return nil
}

func (q *sendQueue) work() {
	q.mu.Lock()
	for len(q.waiting) > 0 {
		job := q.waiting[0]
		q.waiting[0] = nil
		q.waiting = q.waiting[1:]
		q.mu.Unlock()
		<-q.room
		job()
		q.mu.Lock()
		if q.pending--; q.pending == 0 {
			close(q.idle)
		}
	}
	q.running--
	q.mu.Unlock()
}

func (q *sendQueue) drain(ctx context.Context) int {
	q.mu.Lock()
	idle := q.idle
	q.mu.Unlock()
	select {
	case <-idle:
		return 0
	case <-ctx.Done():
	}
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.pending
}
