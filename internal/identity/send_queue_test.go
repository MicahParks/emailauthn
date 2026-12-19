package identity

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

type blockedJobs struct {
	started chan struct{}
	release chan struct{}
	ran     atomic.Int64
}

func newBlockedJobs() *blockedJobs {
	return &blockedJobs{started: make(chan struct{}, sendWorkers+sendQueueSize+1), release: make(chan struct{})}
}

func (b *blockedJobs) job() {
	b.started <- struct{}{}
	<-b.release
	b.ran.Add(1)
}

func (b *blockedJobs) add(t *testing.T, q *sendQueue, n int) {
	t.Helper()
	for range n {
		if err := q.add(context.Background(), b.job); err != nil {
			t.Fatal(err)
		}
	}
}

func (b *blockedJobs) awaitStarts(n int) {
	for range n {
		<-b.started
	}
}

func TestSendQueue(t *testing.T) {
	t.Run("an empty queue is drained", func(t *testing.T) {
		if left := newSendQueue().drain(context.Background()); left != 0 {
			t.Fatalf("%d left in an empty queue", left)
		}
	})

	t.Run("at most sendWorkers send at once", func(t *testing.T) {
		q, jobs := newSendQueue(), newBlockedJobs()
		jobs.add(t, q, sendWorkers+5)
		jobs.awaitStarts(sendWorkers)
		q.mu.Lock()
		running, waiting, pending := q.running, len(q.waiting), q.pending
		q.mu.Unlock()
		if running != sendWorkers || waiting != 5 || pending != sendWorkers+5 {
			t.Fatalf("running %d, waiting %d, pending %d; want %d, 5, %d", running, waiting, pending, sendWorkers, sendWorkers+5)
		}
		close(jobs.release)
		if left := q.drain(context.Background()); left != 0 || jobs.ran.Load() != sendWorkers+5 {
			t.Fatalf("drained with %d left after %d jobs ran", left, jobs.ran.Load())
		}
		q.mu.Lock()
		running = q.running
		q.mu.Unlock()
		if running != 0 {
			t.Fatalf("%d workers stayed after the queue emptied", running)
		}
	})

	t.Run("a full queue waits for room on the caller's context", func(t *testing.T) {
		q, jobs := newSendQueue(), newBlockedJobs()
		jobs.add(t, q, sendWorkers)
		jobs.awaitStarts(sendWorkers)
		jobs.add(t, q, sendQueueSize)
		ended, cancel := context.WithCancel(context.Background())
		cancel()
		if err := q.add(ended, jobs.job); !errors.Is(err, context.Canceled) {
			t.Fatalf("an add to a full queue with an ended context = %v", err)
		}
		added := make(chan error, 1)
		go func() { added <- q.add(context.Background(), jobs.job) }()
		select {
		case err := <-added:
			t.Fatalf("an add to a full queue returned %v without waiting", err)
		default:
		}
		close(jobs.release)
		if err := <-added; err != nil {
			t.Fatal(err)
		}
		if left := q.drain(context.Background()); left != 0 || jobs.ran.Load() != sendWorkers+sendQueueSize+1 {
			t.Fatalf("drained with %d left after %d jobs ran", left, jobs.ran.Load())
		}
	})

	t.Run("drain reports what is left when its context ends", func(t *testing.T) {
		q, jobs := newSendQueue(), newBlockedJobs()
		jobs.add(t, q, sendWorkers+3)
		jobs.awaitStarts(sendWorkers)
		ended, cancel := context.WithCancel(context.Background())
		cancel()
		if left := q.drain(ended); left != sendWorkers+3 {
			t.Fatalf("drain left %d, want %d", left, sendWorkers+3)
		}
		close(jobs.release)
		if left := q.drain(context.Background()); left != 0 {
			t.Fatalf("drain left %d after the jobs were released", left)
		}
	})
}
