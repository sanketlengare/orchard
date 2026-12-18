package controlplane

import (
	"crypto/rand"
	"errors"
	"time"

	"github.com/sanketlengare/orchard/internal/job"
	"github.com/sanketlengare/orchard/internal/scheduler"
	"github.com/sanketlengare/orchard/internal/worker"
)

const claimLeaseDuration = 30 * time.Second

var ErrNoEligibleJob = errors.New("controlplane: no eligible job")

// Attempt records the owner and deadline of a claim. An empty ID denotes a
// manual assignment made through ScheduleJob.
type Attempt struct {
	JobID          string
	WorkerID       string
	ID             string
	LeaseExpiresAt time.Time
}

type Claim struct {
	Attempt
	Command   []string
	Resources job.ResourceRequest
}

// ClaimJob reserves a pending job for workerID. An empty jobID asks for the
// first eligible job in ID order.
func (s *Service) ClaimJob(workerID, jobID string) (Claim, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	requestingWorker, err := s.workerStore.Get(workerID)
	if err != nil {
		return Claim{}, err
	}

	var candidate *job.Job
	if jobID != "" {
		candidate, err = s.jobStore.Get(jobID)
		if err != nil {
			return Claim{}, err
		}
	} else {
		jobs, err := s.jobStore.List()
		if err != nil {
			return Claim{}, err
		}
		for _, j := range jobs {
			if j.Status() == job.StatusPending && requestingWorker.CanRun(j.Resources()) &&
				(candidate == nil || j.ID() < candidate.ID()) {
				candidate = j
			}
		}
		if candidate == nil {
			return Claim{}, ErrNoEligibleJob
		}
	}

	attempt := Attempt{
		JobID:    candidate.ID(),
		WorkerID: requestingWorker.ID(),
		ID:       rand.Text(),
	}
	if _, err := scheduler.Assign([]*worker.Worker{requestingWorker}, candidate); err != nil {
		return Claim{}, err
	}

	attempt.LeaseExpiresAt = s.now().Add(claimLeaseDuration)
	s.assignments[attempt.JobID] = attempt
	return Claim{
		Attempt:   attempt,
		Command:   candidate.Command(),
		Resources: candidate.Resources(),
	}, nil
}
