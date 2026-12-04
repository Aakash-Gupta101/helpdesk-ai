package triage

import (
	"context"
	"sync"
	"testing"
	"time"

	"go.uber.org/zap"

	"github.com/Aakash-Gupta101/helpdesk-ai/internal/model"
)

func TestEnqueueNeverBlocks(t *testing.T) {
	p := NewPool(1, func(context.Context, uint) {}, zap.NewNop()) // not started: nothing drains the queue
	for i := range QueueSize {
		if !p.Enqueue(uint(i + 1)) {
			t.Fatalf("enqueue %d failed before the queue was full", i+1)
		}
	}
	done := make(chan bool)
	go func() { done <- p.Enqueue(999) }()
	select {
	case ok := <-done:
		if ok {
			t.Error("enqueue on a full queue returned true")
		}
	case <-time.After(time.Second):
		t.Fatal("enqueue blocked on a full queue")
	}
}

func TestPoolProcessesTickets(t *testing.T) {
	var mu sync.Mutex
	var got []uint
	var wg sync.WaitGroup
	wg.Add(3)
	p := NewPool(2, func(_ context.Context, id uint) {
		mu.Lock()
		got = append(got, id)
		mu.Unlock()
		wg.Done()
	}, zap.NewNop())
	p.Start()
	for _, id := range []uint{1, 2, 3} {
		p.Enqueue(id)
	}
	wg.Wait()
	p.Stop()
	if len(got) != 3 {
		t.Errorf("processed %v, want 3 tickets", got)
	}
}

func TestStopWaitsForRunningTicketAndSkipsQueue(t *testing.T) {
	started := make(chan uint, 10)
	release := make(chan struct{})
	var mu sync.Mutex
	var finished []uint
	p := NewPool(1, func(_ context.Context, id uint) {
		started <- id
		<-release
		mu.Lock()
		finished = append(finished, id)
		mu.Unlock()
	}, zap.NewNop())
	p.Start()
	p.Enqueue(1)
	p.Enqueue(2)
	p.Enqueue(3)
	<-started // ticket 1 is running

	stopped := make(chan struct{})
	go func() {
		p.Stop()
		close(stopped)
	}()
	select {
	case <-stopped:
		t.Fatal("Stop returned while a ticket was still running")
	case <-time.After(100 * time.Millisecond):
	}

	close(release)
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("Stop did not return after the running ticket finished")
	}
	if len(finished) != 1 || finished[0] != 1 {
		t.Errorf("finished %v, want only ticket 1 (2 and 3 stay pending for Resume)", finished)
	}
	if p.Enqueue(4) {
		t.Error("enqueue after Stop returned true")
	}
	p.Stop() // a second Stop must not panic
}

func TestPanicInOneTicketDoesNotStopTheWorker(t *testing.T) {
	done := make(chan uint, 1)
	p := NewPool(1, func(_ context.Context, id uint) {
		if id == 1 {
			panic("boom")
		}
		done <- id
	}, zap.NewNop())
	p.Start()
	defer p.Stop()
	p.Enqueue(1)
	p.Enqueue(2)
	select {
	case id := <-done:
		if id != 2 {
			t.Errorf("got %d", id)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker died after a panic")
	}
}

type fakeTriageStore struct {
	pending []uint
	failed  []uint
}

func (f *fakeTriageStore) PendingTriageIDs(context.Context) ([]uint, error) { return f.pending, nil }
func (f *fakeTriageStore) SetTriageStatus(_ context.Context, id uint, s model.TriageStatus) error {
	if s == model.TriageFailed {
		f.failed = append(f.failed, id)
	}
	return nil
}

func TestResume(t *testing.T) {
	p := NewPool(1, func(context.Context, uint) {}, zap.NewNop()) // not started
	for i := range QueueSize - 2 {
		p.Enqueue(uint(1000 + i)) // leave room for exactly 2
	}
	store := &fakeTriageStore{pending: []uint{1, 2, 3, 4}}
	queued, err := p.Resume(context.Background(), store)
	if err != nil {
		t.Fatal(err)
	}
	if queued != 2 {
		t.Errorf("queued %d, want 2", queued)
	}
	if len(store.failed) != 2 || store.failed[0] != 3 || store.failed[1] != 4 {
		t.Errorf("marked failed %v, want [3 4]", store.failed)
	}
}
