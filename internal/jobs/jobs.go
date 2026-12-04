// Package jobs is the process-wide simulation job queue: one job per
// workspace, at most N simulation jobs at once across the machine, each with
// a wall-clock timeout. Wall time is allowed here, at the process edge; the
// simulator itself only reads its virtual clock.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"time"

	"gridrc/internal/refusal"
)

// Status is a job's lifecycle state.
type Status string

// Job states. A job moves queued -> running -> one of the three final states.
const (
	StatusQueued     Status = "queued"
	StatusRunning    Status = "running"
	StatusDone       Status = "done"
	StatusFailed     Status = "failed"
	StatusIncomplete Status = "incomplete" // timed out; partial results discarded
)

// Job is one queued or running simulation job.
type Job struct {
	ID          string `json:"id"`
	WorkspaceID string `json:"workspaceId"`
	Kind        string `json:"kind"`
	Label       string `json:"label"`
	Status      Status `json:"status"`
	Done        int    `json:"done"`
	Total       int    `json:"total"`
	Error       string `json:"error,omitempty"`
	Position    int    `json:"position"`
}

// RunFunc does the work, reporting progress.
type RunFunc func(ctx context.Context, progress func(done, total int)) error

// Notify is called on every job state change.
type Notify func(Job)

// Queue runs jobs.
type Queue struct {
	sem     chan struct{}
	mu      sync.Mutex
	active  map[string]*Job // by workspace
	waiting []*Job
	seq     atomic.Int64
	base    context.Context
	wg      sync.WaitGroup
}

// New creates a queue with the given concurrency.
func New(ctx context.Context, concurrency int) *Queue {
	if concurrency < 1 {
		concurrency = 1
	}
	return &Queue{sem: make(chan struct{}, concurrency), active: map[string]*Job{}, base: ctx}
}

// ErrIncomplete is returned by a RunFunc whose work timed out.
var ErrIncomplete = errors.New("incomplete")

// Submit queues a job. A workspace with a queued or running job is refused.
func (q *Queue) Submit(wsID, kind, label string, timeout time.Duration, run RunFunc, notify Notify) (Job, error) {
	q.mu.Lock()
	if j, busy := q.active[wsID]; busy {
		q.mu.Unlock()
		return Job{}, refusal.Newf(refusal.JobBusy, "wait for it to finish; progress shows in the job bar",
			"this workspace already has a %s job (%s) %s", j.Kind, j.Label, j.Status)
	}
	j := &Job{ID: fmt.Sprintf("JOB-%d", q.seq.Add(1)), WorkspaceID: wsID, Kind: kind, Label: label, Status: StatusQueued}
	q.active[wsID] = j
	q.waiting = append(q.waiting, j)
	q.renumber()
	snap := *j
	q.mu.Unlock()
	notify(snap)
	q.wg.Add(1)
	go q.execute(j, timeout, run, notify)
	return snap, nil
}

func (q *Queue) renumber() {
	for i, w := range q.waiting {
		w.Position = i + 1
	}
}

func (q *Queue) update(j *Job, f func(*Job), notify Notify) {
	q.mu.Lock()
	f(j)
	snap := *j
	q.mu.Unlock()
	notify(snap)
}

func (q *Queue) execute(j *Job, timeout time.Duration, run RunFunc, notify Notify) {
	defer q.wg.Done()
	select {
	case q.sem <- struct{}{}:
	case <-q.base.Done():
		q.finish(j, StatusFailed, "server shutting down", notify)
		return
	}
	defer func() { <-q.sem }()
	q.mu.Lock()
	for i, w := range q.waiting {
		if w == j {
			q.waiting = append(q.waiting[:i], q.waiting[i+1:]...)
			break
		}
	}
	q.renumber()
	j.Status, j.Position = StatusRunning, 0
	snap := *j
	q.mu.Unlock()
	notify(snap)
	ctx, cancel := context.WithTimeout(q.base, timeout)
	defer cancel()
	err := func() (err error) {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("job panicked: %v", r)
			}
		}()
		return run(ctx, func(done, total int) {
			q.update(j, func(j *Job) { j.Done, j.Total = done, total }, notify)
		})
	}()
	switch {
	case err == nil:
		q.finish(j, StatusDone, "", notify)
	case errors.Is(err, ErrIncomplete):
		q.finish(j, StatusIncomplete, err.Error(), notify)
	default:
		q.finish(j, StatusFailed, err.Error(), notify)
	}
}

func (q *Queue) finish(j *Job, status Status, msg string, notify Notify) {
	q.mu.Lock()
	j.Status, j.Error = status, msg
	if q.active[j.WorkspaceID] == j {
		delete(q.active, j.WorkspaceID)
	}
	snap := *j
	q.mu.Unlock()
	notify(snap)
}

// Active returns the workspace's current job, if any.
func (q *Queue) Active(wsID string) (Job, bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	j, ok := q.active[wsID]
	if !ok {
		return Job{}, false
	}
	return *j, true
}

// Wait blocks until all jobs finish (tests and shutdown).
func (q *Queue) Wait() { q.wg.Wait() }

// WaitTimeout waits for all jobs to finish, or for d to pass. It reports
// whether every job finished. Jobs observe the queue's base context, so
// cancelling it first makes running jobs return promptly.
func (q *Queue) WaitTimeout(d time.Duration) bool {
	done := make(chan struct{})
	go func() {
		q.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
		return true
	case <-time.After(d):
		return false
	}
}
