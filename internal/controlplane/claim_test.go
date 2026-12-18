package controlplane

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/sanketlengare/orchard/internal/job"
	"github.com/sanketlengare/orchard/internal/scheduler"
	"github.com/sanketlengare/orchard/internal/store"
	"github.com/sanketlengare/orchard/internal/worker"
)

func TestClaimJobConcurrent(t *testing.T) {
	service, err := NewService(store.NewMemoryJobStore(), store.NewMemoryWorkerStore())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	service.now = func() time.Time { return now }

	capacity := worker.Capacity{CPUCores: 1, MemoryMiB: 256}
	workers := make([]*worker.Worker, 0, 2)
	for _, id := range []string{"worker1", "worker2"} {
		w, err := service.RegisterWorker(id, capacity)
		if err != nil {
			t.Fatal(err)
		}
		workers = append(workers, w)
	}
	command := []string{"echo", "hello"}
	submitted, err := service.SubmitJob("job1", command, job.ResourceRequest(capacity))
	if err != nil {
		t.Fatal(err)
	}

	type result struct {
		workerID string
		claim    Claim
		err      error
	}
	start := make(chan struct{})
	results := make(chan result, len(workers))
	for _, w := range workers {
		go func(id string) {
			<-start
			claim, err := service.ClaimJob(id, "")
			results <- result{id, claim, err}
		}(w.ID())
	}
	close(start)

	var winner Claim
	successes, empty := 0, 0
	for range workers {
		result := <-results
		switch {
		case result.err == nil:
			successes++
			winner = result.claim
			if winner.WorkerID != result.workerID {
				t.Errorf("claim worker = %q, want %q", winner.WorkerID, result.workerID)
			}
		case errors.Is(result.err, ErrNoEligibleJob):
			empty++
		default:
			t.Errorf("unexpected claim error: %v", result.err)
		}
	}
	if successes != 1 || empty != 1 {
		t.Fatalf("got %d successful claims and %d empty claims, want one of each", successes, empty)
	}
	if winner.JobID != submitted.ID() || winner.ID == "" ||
		!winner.LeaseExpiresAt.Equal(now.Add(30*time.Second)) ||
		!slices.Equal(winner.Command, command) || winner.Resources != submitted.Resources() {
		t.Fatalf("unexpected winning claim: %+v", winner)
	}
	if submitted.Status() != job.StatusRunning || len(service.assignments) != 1 ||
		service.assignments[submitted.ID()] != winner.Attempt {
		t.Fatal("expected one recorded attempt for the running job")
	}
	for _, w := range workers {
		want := capacity
		if w.ID() == winner.WorkerID {
			want = worker.Capacity{}
		}
		if got := w.AvailableCapacity(); got != want {
			t.Errorf("%s available capacity = %+v, want %+v", w.ID(), got, want)
		}
	}
	if _, err := service.AssignedWorker(submitted.ID()); !errors.Is(err, ErrAssignmentNotFound) {
		t.Errorf("legacy lookup for claimed job = %v, want assignment not found", err)
	}
	if err := service.FinishJob(submitted.ID(), job.StatusSucceeded); !errors.Is(err, ErrAssignmentNotFound) {
		t.Errorf("legacy finish for claimed job = %v, want assignment not found", err)
	}
	if submitted.Status() != job.StatusRunning || service.assignments[submitted.ID()] != winner.Attempt {
		t.Fatal("legacy finish changed the claimed job")
	}
}

func TestClaimJobFailurePreservesExistingReservation(t *testing.T) {
	service, err := NewService(store.NewMemoryJobStore(), store.NewMemoryWorkerStore())
	if err != nil {
		t.Fatal(err)
	}
	capacity := worker.Capacity{CPUCores: 1, MemoryMiB: 256}
	w, err := service.RegisterWorker("worker1", capacity)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"job1", "job2"} {
		if _, err := service.SubmitJob(id, []string{"echo", id}, job.ResourceRequest(capacity)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := service.ScheduleJob("job1"); err != nil {
		t.Fatal(err)
	}
	before := w.AvailableCapacity()
	existing := service.assignments["job1"]

	if _, err := service.ClaimJob(w.ID(), "job2"); !errors.Is(err, scheduler.ErrNoSuitableWorker) {
		t.Fatalf("claim error = %v, want no suitable worker", err)
	}
	pending, err := service.GetJob("job2")
	if err != nil {
		t.Fatal(err)
	}
	if pending.Status() != job.StatusPending || w.AvailableCapacity() != before ||
		len(service.assignments) != 1 || service.assignments["job1"] != existing {
		t.Fatal("rejected claim changed job status, capacity, or assignments")
	}
	if err := service.FinishJob("job1", job.StatusSucceeded); err != nil {
		t.Fatal(err)
	}
	if _, err := service.ClaimJob(w.ID(), "job2"); err != nil {
		t.Fatalf("claim after releasing capacity: %v", err)
	}
}
