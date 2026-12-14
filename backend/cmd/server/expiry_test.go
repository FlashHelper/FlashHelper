package main

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

type blockingExpirer struct {
	started  chan struct{}
	finished atomic.Bool
	limit    atomic.Int32
}

func (s *blockingExpirer) ExpireDue(ctx context.Context, limit int) (int, error) {
	s.limit.Store(int32(limit))
	close(s.started)
	<-ctx.Done()
	s.finished.Store(true)
	return 0, ctx.Err()
}

func TestExpiryWorkerCancelsAndDrainsBeforeCleanup(t *testing.T) {
	s := &blockingExpirer{started: make(chan struct{})}
	stop := startExpiryWorker(context.Background(), s, time.Hour)
	select {
	case <-s.started:
	case <-time.After(5 * time.Second):
		stop()
		t.Fatal("worker did not run its initial batch")
	}
	done := make(chan struct{})
	go func() { stop(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("worker did not stop after cancellation")
	}
	if !s.finished.Load() || s.limit.Load() != 100 {
		t.Fatal("worker cleanup preceded active batch completion")
	}
}
