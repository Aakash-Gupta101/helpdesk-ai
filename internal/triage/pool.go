package triage

import (
	"context"
	"fmt"
	"sync"
	"sync/atomic"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

// QueueSize is how many ticket IDs can wait for a worker (course: about 100).
const QueueSize = 100

// ProcessFunc triages one ticket. Worker.Process is the real one.
type ProcessFunc func(ctx context.Context, ticketID uint)

// Pool runs triage in the background so POST /tickets never waits for the model.
//
//	request → Enqueue(id) → [ buffered channel of IDs ] → N worker goroutines → ProcessFunc
type Pool struct {
	jobs    chan uint
	workers int
	process ProcessFunc
	log     *zap.Logger
	wg      sync.WaitGroup // counts running workers, so Stop can wait for them

	// mu guards closed. Sending on a closed channel panics, so Enqueue
	// checks closed while holding the lock, and Stop sets it before closing.
	mu       sync.RWMutex
	closed   bool
	stopping atomic.Bool // set by Stop: queued IDs are skipped, not processed
}

func NewPool(workers int, process ProcessFunc, log *zap.Logger) *Pool {
	return &Pool{
		jobs:    make(chan uint, QueueSize),
		workers: workers,
		process: process,
		log:     log,
	}
}

// Start launches the worker goroutines.
func (p *Pool) Start() {
	for i := range p.workers {
		p.wg.Add(1)
		go p.work(i + 1)
	}
}

func (p *Pool) work(n int) {
	defer p.wg.Done()
	for id := range p.jobs { // ends when Stop closes the channel
		if p.stopping.Load() {
			continue // shutting down: leave it pending, Resume picks it up next start
		}
		p.runOne(n, id)
	}
}

// runOne processes one ticket. A panic in one ticket is logged and does
// not kill the worker or the server.
func (p *Pool) runOne(n int, id uint) {
	defer func() {
		if r := recover(); r != nil {
			p.log.Error("triage worker panic", zap.Int("worker", n), zap.Uint("ticket_id", id), zap.Any("panic", r))
		}
	}()
	p.process(context.Background(), id)
}

// Enqueue adds a ticket without ever blocking. It returns false when the
// queue is full or the pool is stopped; the caller marks triage failed so
// staff can re-run it later.
func (p *Pool) Enqueue(ticketID uint) bool {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.closed {
		return false
	}
	select {
	case p.jobs <- ticketID:
		return true
	default: // queue full: don't wait
		return false
	}
}

// Stop lets each worker finish the ticket it is on, skips the rest of the
// queue, and waits for all workers to exit.
func (p *Pool) Stop() {
	p.stopping.Store(true)
	p.mu.Lock()
	if !p.closed {
		p.closed = true
		close(p.jobs)
	}
	p.mu.Unlock()
	p.wg.Wait()
}

// TriageStore is what Resume needs from the ticket repository.
type TriageStore interface {
	PendingTriageIDs(ctx context.Context) ([]uint, error)
	SetTriageStatus(ctx context.Context, id uint, status model.TriageStatus) error
}

// Resume re-queues tickets left pending by a restart. Any that do not fit
// in the queue are marked failed so staff can re-run them.
func (p *Pool) Resume(ctx context.Context, tickets TriageStore) (int, error) {
	ids, err := tickets.PendingTriageIDs(ctx)
	if err != nil {
		return 0, fmt.Errorf("list pending tickets: %w", err)
	}
	queued := 0
	for _, id := range ids {
		if p.Enqueue(id) {
			queued++
			continue
		}
		if err := tickets.SetTriageStatus(ctx, id, model.TriageFailed); err != nil {
			return queued, err
		}
	}
	return queued, nil
}
