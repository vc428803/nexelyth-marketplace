package repository

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

func TestAuctionReadsShareAConcurrentLoad(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cache := newAuctionReadCache(func(context.Context, string) (int, error) {
		if calls.Add(1) == 1 {
			close(started)
		}
		<-release
		return 1100, nil
	})
	type result struct {
		value int
		err   error
	}
	results := make(chan result, 50)
	read := func() { value, err := cache.get(ctx, "listing"); results <- result{value, err} }
	go read()
	<-started
	canceled, stop := context.WithCancel(ctx)
	stop()
	if _, err := cache.get(canceled, "listing"); !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled waiter got %v", err)
	}
	for i := 1; i < 50; i++ {
		go read()
	}
	close(release)
	for i := 0; i < 50; i++ {
		r := <-results
		if r.err != nil || r.value != 1100 {
			t.Fatalf("read = %+v", r)
		}
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("database loads = %d, want 1", got)
	}
}

func TestAuctionReadInvalidationDetachesOldQuery(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started, release := make(chan struct{}), make(chan struct{})
	var calls atomic.Int32
	cache := newAuctionReadCache(func(context.Context, string) (int, error) {
		if calls.Add(1) == 1 {
			close(started)
			<-release
			return 1000, nil
		}
		return 1100, nil
	})
	old := make(chan int, 1)
	go func() { value, _ := cache.get(ctx, "a"); old <- value }()
	<-started
	cache.invalidate("a")
	value, err := cache.get(ctx, "a")
	close(release)
	if err != nil || value != 1100 {
		t.Fatalf("post-commit read = %d, %v", value, err)
	}
	if got := <-old; got != 1000 {
		t.Fatalf("original read = %d", got)
	}
	value, err = cache.get(ctx, "a")
	if err != nil || value != 1100 || calls.Load() != 2 {
		t.Fatalf("fresh cache = %d, %v, %d loads", value, err, calls.Load())
	}
}

func TestAuctionReadsRetryFailureAndExpiredResult(t *testing.T) {
	var calls int
	cache := newAuctionReadCache(func(context.Context, string) (int, error) {
		calls++
		if calls == 1 {
			return 0, errors.New("database unavailable")
		}
		return calls, nil
	})
	ctx := context.Background()
	if _, err := cache.get(ctx, "a"); err == nil {
		t.Fatal("failure was swallowed")
	}
	if value, err := cache.get(ctx, "a"); err != nil || value != 2 {
		t.Fatalf("retry = %d, %v", value, err)
	}
	cache.mu.Lock()
	cache.entries["a"].expires = time.Now().Add(-time.Second)
	cache.mu.Unlock()
	if value, err := cache.get(ctx, "a"); err != nil || value != 3 {
		t.Fatalf("expired read = %d, %v", value, err)
	}
}
