package repository

import (
	"context"
	"sync"
	"time"

	"todo_api/internal/models"

	"github.com/jackc/pgx/v5/pgxpool"
)

const auctionReadTTL = 250 * time.Millisecond
const auctionReadMaxEntries = 256

// AuctionReads shares public auction reads across viewers within one API process.
type AuctionReads struct {
	listing *auctionReadCache[*models.AuctionListing]
	bids    *auctionReadCache[[]models.AuctionBid]
}

func NewAuctionReads(pool *pgxpool.Pool) *AuctionReads {
	return &AuctionReads{
		listing: newAuctionReadCache(func(ctx context.Context, id string) (*models.AuctionListing, error) {
			return GetAuctionListingByID(ctx, pool, id)
		}),
		bids: newAuctionReadCache(func(ctx context.Context, id string) ([]models.AuctionBid, error) {
			return GetAuctionBidsByListingID(ctx, pool, id)
		}),
	}
}

func (r *AuctionReads) Listing(ctx context.Context, id string) (*models.AuctionListing, error) {
	return r.listing.get(ctx, id)
}

func (r *AuctionReads) Bids(ctx context.Context, id string) ([]models.AuctionBid, error) {
	return r.bids.get(ctx, id)
}

// Invalidate detaches pre-commit reads before announcing a committed bid or settlement.
// An older in-flight result can finish for its original callers but cannot repopulate the key.
func (r *AuctionReads) Invalidate(id string) {
	r.listing.invalidate(id)
	r.bids.invalidate(id)
}

type auctionReadEntry[T any] struct {
	done    chan struct{}
	value   T
	err     error
	expires time.Time
}

type auctionReadCache[T any] struct {
	mu      sync.Mutex
	entries map[string]*auctionReadEntry[T]
	load    func(context.Context, string) (T, error)
}

func newAuctionReadCache[T any](load func(context.Context, string) (T, error)) *auctionReadCache[T] {
	return &auctionReadCache[T]{entries: make(map[string]*auctionReadEntry[T]), load: load}
}

func (r *auctionReadCache[T]) get(ctx context.Context, id string) (T, error) {
	r.mu.Lock()
	entry := r.entries[id]
	now := time.Now()
	if entry != nil && !entry.expires.IsZero() && !now.Before(entry.expires) {
		delete(r.entries, id)
		entry = nil
	}
	if entry == nil {
		if !r.makeRoom() {
			r.mu.Unlock()
			return r.load(ctx, id)
		}
		entry = &auctionReadEntry[T]{done: make(chan struct{})}
		r.entries[id] = entry
		// Each waiter can cancel independently. Repository timeouts bound the shared load.
		go r.finish(id, entry)
	}
	r.mu.Unlock()

	select {
	case <-entry.done:
		return entry.value, entry.err
	case <-ctx.Done():
		var zero T
		return zero, ctx.Err()
	}
}

func (r *auctionReadCache[T]) finish(id string, entry *auctionReadEntry[T]) {
	entry.value, entry.err = r.load(context.Background(), id)
	r.mu.Lock()
	if entry.err != nil {
		if r.entries[id] == entry {
			delete(r.entries, id)
		}
	} else {
		entry.expires = time.Now().Add(auctionReadTTL)
	}
	close(entry.done)
	r.mu.Unlock()
}

func (r *auctionReadCache[T]) invalidate(id string) {
	r.mu.Lock()
	delete(r.entries, id)
	r.mu.Unlock()
}

// makeRoom runs under mu. In-flight entries stay attached to their waiters.
func (r *auctionReadCache[T]) makeRoom() bool {
	if len(r.entries) < auctionReadMaxEntries {
		return true
	}
	var oldest time.Time
	var key string
	for id, entry := range r.entries {
		if !entry.expires.IsZero() && (oldest.IsZero() || entry.expires.Before(oldest)) {
			oldest = entry.expires
			key = id
		}
	}
	if oldest.IsZero() {
		return false
	}
	delete(r.entries, key)
	return true
}
