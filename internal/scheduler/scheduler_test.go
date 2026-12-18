package scheduler

import (
	"errors"
	"testing"

	"github.com/sanketlengare/orchard/internal/job"
	"github.com/sanketlengare/orchard/internal/worker"
)

func mustWorker(t *testing.T, id string, total worker.Capacity) *worker.Worker {
	t.Helper()
	w, err := worker.New(id, total)
	if err != nil {
		t.Fatalf("failed to create worker: %v", err)
	}
	return w
}

func mustJob(t *testing.T, id string, command []string, resources job.ResourceRequest) *job.Job {
	t.Helper()
	j, err := job.New(id, command, resources)
	if err != nil {
		t.Fatalf("failed to create job: %v", err)
	}
	return j
}

func TestReserveAndStartRollsBackOnTransitionFailure(t *testing.T) {
	capacity := worker.Capacity{CPUCores: 2, MemoryMiB: 512}
	w := mustWorker(t, "worker1", capacity)
	j := mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest(capacity))
	// Model the job status changing after Assign's initial pending check.
	if err := j.TransitionTo(job.StatusRunning); err != nil {
		t.Fatal(err)
	}

	if err := reserveAndStart(w, j); !errors.Is(err, job.ErrInvalidTransition) {
		t.Fatalf("start error = %v, want invalid transition", err)
	}
	if got := w.AvailableCapacity(); got != capacity {
		t.Errorf("capacity after rollback = %+v, want %+v", got, capacity)
	}
	if got := j.Status(); got != job.StatusRunning {
		t.Errorf("status after rollback = %v, want %v", got, job.StatusRunning)
	}
}

func TestSelect(t *testing.T) {
	tests := []struct {
		name      string
		workers   []*worker.Worker
		request   job.ResourceRequest
		wantIndex int
		wantErr   error
	}{
		{
			name:      "first worker can run request",
			workers:   []*worker.Worker{mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192})},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: 0,
			wantErr:   nil,
		},
		{
			name: "First cannot run it, but second can",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 1, MemoryMiB: 1024}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: 1,
			wantErr:   nil,
		},
		{
			name: "Multiple workers can run it; first compatible worker wins",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: 0,
			wantErr:   nil,
		},
		{
			name: "Exact-capacity fit works",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 2, MemoryMiB: 4096}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: 0,
			wantErr:   nil,
		},
		{
			name: "No worker has enough CPU",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 1, MemoryMiB: 8192}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 1, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrNoSuitableWorker,
		},
		{
			name: "No worker has enough memory",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 2048}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 2048}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrNoSuitableWorker,
		},
		{
			name:      "Empty worker slice",
			workers:   []*worker.Worker{},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrNoSuitableWorker,
		},
		{
			name:      "Nil worker slice",
			workers:   nil,
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrNoSuitableWorker,
		},
		{
			name: "Nil worker in slice",
			workers: []*worker.Worker{
				nil,
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
			wantIndex: 1,
			wantErr:   nil,
		},
		{
			name: "Zero CPU request",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 0, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrInvalidResourceRequest,
		},
		{
			name: "Zero Memory request",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: 0},
			wantIndex: -1,
			wantErr:   ErrInvalidResourceRequest,
		},
		{
			name: "Negative CPU request",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: -1, MemoryMiB: 4096},
			wantIndex: -1,
			wantErr:   ErrInvalidResourceRequest,
		},
		{
			name: "Negative Memory request",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			request:   job.ResourceRequest{CPUCores: 2, MemoryMiB: -1024},
			wantIndex: -1,
			wantErr:   ErrInvalidResourceRequest,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selected, err := Select(tt.workers, tt.request)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Select() error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantIndex == -1 {
				if selected != nil {
					t.Fatalf("Select() worker = %v, want nil", selected)
				}
				return
			}

			want := tt.workers[tt.wantIndex]
			if selected != want {
				t.Fatalf("Select() worker = %v, want %v", selected, want)
			}
		})
	}
}

func TestSelectUsesAvailableCapacity(t *testing.T) {
	first := mustWorker(t, "worker1", worker.Capacity{
		CPUCores:  4,
		MemoryMiB: 8192,
	})
	second := mustWorker(t, "worker2", worker.Capacity{
		CPUCores:  4,
		MemoryMiB: 8192,
	})

	request := job.ResourceRequest{
		CPUCores:  3,
		MemoryMiB: 4096,
	}

	if err := first.Reserve(request); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}

	selected, err := Select([]*worker.Worker{first, second}, request)
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}

	if selected != second {
		t.Fatalf("Select() worker = %v, want second worker", selected)
	}
}

func TestSelectDoesNotReserveCapacity(t *testing.T) {
	candidate := mustWorker(t, "worker1", worker.Capacity{
		CPUCores:  4,
		MemoryMiB: 8192,
	})
	request := job.ResourceRequest{
		CPUCores:  2,
		MemoryMiB: 4096,
	}
	before := candidate.AvailableCapacity()

	selected, err := Select([]*worker.Worker{candidate}, request)
	if err != nil {
		t.Fatalf("Select() error = %v", err)
	}
	if selected != candidate {
		t.Fatalf("Select() worker = %v, want %v", selected, candidate)
	}

	after := candidate.AvailableCapacity()
	if after != before {
		t.Fatalf("available capacity = %+v, want unchanged %+v", after, before)
	}
}

func TestAssign(t *testing.T) {
	tests := []struct {
		name      string
		workers   []*worker.Worker
		candidate *job.Job
		wantIndex int
		wantErr   error
	}{
		{
			name: "Assigns pending job to first suitable worker",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			candidate: mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			wantIndex: 0,
			wantErr:   nil,
		},
		{
			name: "Skips insufficient first worker and assigns second",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 1, MemoryMiB: 1024}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			candidate: mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			wantIndex: 1,
			wantErr:   nil,
		},
		{
			name: "Exact-capacity assignment leaves zero available capacity",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 2, MemoryMiB: 4096}),
			},
			candidate: mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			wantIndex: 0,
			wantErr:   nil,
		},
		{
			name: "No suitable worker",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 1, MemoryMiB: 1024}),
				mustWorker(t, "worker2", worker.Capacity{CPUCores: 1, MemoryMiB: 1024}),
			},
			candidate: mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			wantIndex: -1,
			wantErr:   ErrNoSuitableWorker,
		},
		{
			name: "Nil job returns ErrJobRequired",
			workers: []*worker.Worker{
				mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			},
			candidate: nil,
			wantIndex: -1,
			wantErr:   ErrJobRequired,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			selected, err := Assign(tt.workers, tt.candidate)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("Assign() error = %v, want %v", err, tt.wantErr)
			}

			if tt.wantIndex == -1 {
				if selected != nil {
					t.Fatalf("Assign() worker = %v, want nil", selected)
				}
				return
			}

			want := tt.workers[tt.wantIndex]
			if selected != want {
				t.Fatalf("Assign() worker = %v, want %v", selected, want)
			}
		})
	}
}

func TestDoubleAssignSameJob(t *testing.T) {
	workers := []*worker.Worker{
		mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
		mustWorker(t, "worker2", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
	}
	candidate := mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096})

	// First assignment should succeed
	selected, err := Assign(workers, candidate)
	if err != nil {
		t.Fatalf("Assign() error = %v, want nil", err)
	}
	if selected == nil {
		t.Fatal("Assign() worker = nil, want a worker")
	}

	afterFirst := selected.AvailableCapacity()

	// Second assignment should fail because the job is no longer pending
	selected, err = Assign(workers, candidate)
	if !errors.Is(err, ErrJobNotPending) {
		t.Fatalf("Assign() error = %v, want %v", err, ErrJobNotPending)
	}
	if selected != nil {
		t.Fatalf("Assign() worker = %v, want nil", selected)
	}

	if available := workers[0].AvailableCapacity(); available != afterFirst {
		t.Fatalf("available capacity = %+v, want unchanged %+v", available, afterFirst)
	}

	if candidate.Status() != job.StatusRunning {
		t.Fatalf("job status = %v, want %v", candidate.Status(), job.StatusRunning)
	}
}

func TestAssignUpdatesJobAndWorkerState(t *testing.T) {
	first := mustWorker(t, "worker1", worker.Capacity{
		CPUCores:  4,
		MemoryMiB: 8192,
	})
	second := mustWorker(t, "worker2", worker.Capacity{
		CPUCores:  4,
		MemoryMiB: 8192,
	})
	candidate := mustJob(
		t,
		"job1",
		[]string{"echo", "hello"},
		job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096},
	)

	secondBefore := second.AvailableCapacity()

	selected, err := Assign([]*worker.Worker{first, second}, candidate)
	if err != nil {
		t.Fatalf("Assign() error = %v", err)
	}
	if selected != first {
		t.Fatalf("Assign() worker = %v, want first worker", selected)
	}

	if candidate.Status() != job.StatusRunning {
		t.Fatalf("job status = %v, want %v", candidate.Status(), job.StatusRunning)
	}

	wantAvailable := worker.Capacity{CPUCores: 2, MemoryMiB: 4096}
	if available := first.AvailableCapacity(); available != wantAvailable {
		t.Fatalf("first worker capacity = %+v, want %+v", available, wantAvailable)
	}

	if available := second.AvailableCapacity(); available != secondBefore {
		t.Fatalf("second worker capacity = %+v, want unchanged %+v", available, secondBefore)
	}
}

func TestFinish(t *testing.T) {
	tests := []struct {
		name           string
		assignedWorker worker.Worker
		candidateJob   job.Job
		finalStatus    job.Status
		running        bool
		wantErr        error
	}{
		{
			name:           "assigned job finishes as succeeded",
			assignedWorker: *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			candidateJob:   *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			finalStatus:    job.StatusSucceeded,
			running:        true,
			wantErr:        nil,
		},
		{
			name:           "assigned job finishes as failed",
			assignedWorker: *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			candidateJob:   *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			finalStatus:    job.StatusFailed,
			running:        true,
			wantErr:        nil,
		},

		{
			name:           "non-running job returns ErrJobNotRunning",
			assignedWorker: *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			candidateJob:   *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			finalStatus:    job.StatusFailed,
			running:        false,
			wantErr:        ErrJobNotRunning,
		},
		{
			name:           "invalid final status",
			assignedWorker: *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 8192}),
			candidateJob:   *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 4096}),
			finalStatus:    job.StatusPending,
			running:        true,
			wantErr:        ErrInvalidFinalStatus,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {

			before := tt.assignedWorker.AvailableCapacity()

			if tt.running {
				transitionErr := tt.candidateJob.TransitionTo(job.StatusRunning)

				if transitionErr != nil {
					t.Fatalf("TransitionTo() error = %v", transitionErr)
				}
			}

			err := tt.assignedWorker.Reserve(tt.candidateJob.Resources())

			if err != nil {
				t.Fatalf("Reserve() error = %v", err)
			}

			statusBeforeFinish := tt.candidateJob.Status()
			capacityBeforeFinish := tt.assignedWorker.AvailableCapacity()
			err = Finish(&tt.assignedWorker, &tt.candidateJob, tt.finalStatus)

			if !errors.Is(err, tt.wantErr) {
				t.Fatalf("finish() error = %v, want %v", err, tt.wantErr)
			}

			if err != nil {
				if status := tt.candidateJob.Status(); status != statusBeforeFinish {
					t.Fatalf("job status = %v, want unchanged %v", status, statusBeforeFinish)
				}

				if capacity := tt.assignedWorker.AvailableCapacity(); capacity != capacityBeforeFinish {
					t.Fatalf(
						"available capacity = %+v, want unchanged %+v",
						capacity,
						capacityBeforeFinish,
					)
				}

				return
			}

			if tt.candidateJob.Status() != tt.finalStatus {
				t.Fatalf("job status = %v, want %v", tt.candidateJob.Status(), tt.finalStatus)
			}

			if tt.assignedWorker.AvailableCapacity() != before {
				t.Errorf("Available capacity = %v, want %v", tt.assignedWorker.AvailableCapacity(), before)
			}

		})
	}
}

func TestNilJobAndWorker(t *testing.T) {
	worker := *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 4096})
	candidateJob := *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 2048})
	finalStatus := job.StatusSucceeded

	// nil job

	nilJobErr := Finish(&worker, nil, finalStatus)

	if !errors.Is(nilJobErr, ErrJobRequired) {
		t.Fatalf("Finish() error = %v, want %v", nilJobErr, ErrJobRequired)
	}

	// nil worker

	nilWorkerErr := Finish(nil, &candidateJob, finalStatus)

	if !errors.Is(nilWorkerErr, ErrWorkerRequired) {
		t.Fatalf("Finish() error = %v, want %v", nilWorkerErr, ErrWorkerRequired)
	}
}

func TestFinishSameJobTwice(t *testing.T) {
	worker := *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 4096})
	candidateJob := *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 2048})
	finalStatus := job.StatusSucceeded

	transitionErr := candidateJob.TransitionTo(job.StatusRunning)
	if transitionErr != nil {
		t.Fatalf("TransitionTo() error = %v", transitionErr)
	}

	if err := worker.Reserve(candidateJob.Resources()); err != nil {
		t.Fatalf("Reserve() error = %v", err)
	}

	// success on first finish

	err := Finish(&worker, &candidateJob, finalStatus)
	statusAfterFirst := candidateJob.Status()
	capacityAfterFirst := worker.AvailableCapacity()

	if err != nil {
		t.Fatalf("Finish() error = %v", err)
	}

	// fails on second finish

	err = Finish(&worker, &candidateJob, finalStatus)

	if status := candidateJob.Status(); status != statusAfterFirst {
		t.Fatalf("job status = %v, want unchanged %v", status, statusAfterFirst)
	}

	if capacity := worker.AvailableCapacity(); capacity != capacityAfterFirst {
		t.Fatalf(
			"available capacity = %+v, want unchanged %+v",
			capacity,
			capacityAfterFirst,
		)
	}

	if !errors.Is(err, ErrJobNotRunning) {
		t.Fatalf("Finish() error = %v, want %v", err, ErrJobNotRunning)
	}
}

func TestNoWorkerReservation(t *testing.T) {
	assignedWorker := *mustWorker(t, "worker1", worker.Capacity{CPUCores: 4, MemoryMiB: 4096})
	candidateJob := *mustJob(t, "job1", []string{"echo", "hello"}, job.ResourceRequest{CPUCores: 2, MemoryMiB: 2048})
	finalStatus := job.StatusSucceeded

	transitionErr := candidateJob.TransitionTo(job.StatusRunning)
	if transitionErr != nil {
		t.Fatalf("TransitionTo() error = %v", transitionErr)
	}

	err := Finish(&assignedWorker, &candidateJob, finalStatus)

	wantErr := worker.ErrReleaseExceedsUsage

	if !errors.Is(err, wantErr) {
		t.Fatalf("Finish() error = %v, want %v", err, wantErr)
	}

	if candidateJob.Status() != job.StatusRunning {
		t.Fatalf(
			"job status = %v, want %v",
			candidateJob.Status(),
			job.StatusRunning,
		)
	}

}
