// Package jobs is the single in-process scheduler (AD-25). Periodic work is
// registered with it; it runs one job at a time, and every job must be safe
// to run twice or after a crash. Only the pruning jobs and attachment cleanup
// write through ports directly; any other job that changes data dispatches
// commands. Backup is not a job: it runs on request (AD-21).
package jobs

import (
	"context"
	"fmt"
	"log/slog"
	"runtime/debug"
	"sync"
	"time"
)

// Job is one periodic, idempotent piece of work.
type Job struct {
	Name string
	// Every is the interval between runs; the job also runs at start.
	Every time.Duration
	// Run does the work. now is the scheduler's clock at the run.
	Run func(ctx context.Context, now time.Time) error
}

// Scheduler runs registered jobs one at a time.
type Scheduler struct {
	log  *slog.Logger
	now  func() time.Time
	tick time.Duration

	mu   sync.Mutex
	jobs []*scheduled
}

type scheduled struct {
	Job
	next time.Time
}

// New returns a scheduler logging to log (nil discards).
func New(log *slog.Logger) *Scheduler {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	return &Scheduler{log: log, now: time.Now, tick: time.Minute}
}

// Register adds a job. It panics on a duplicate name or a non-positive
// interval.
func (s *Scheduler) Register(j Job) {
	if j.Every <= 0 || j.Run == nil {
		panic(fmt.Sprintf("jobs: job %q needs an interval and a Run", j.Name))
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, x := range s.jobs {
		if x.Name == j.Name {
			panic(fmt.Sprintf("jobs: job %q registered twice", j.Name))
		}
	}
	s.jobs = append(s.jobs, &scheduled{Job: j})
}

// RunDue runs, one after another, every job whose time has come (all of
// them on the first call), and returns the first error. Run calls it on
// every tick; tests call it directly.
func (s *Scheduler) RunDue(ctx context.Context) error {
	s.mu.Lock()
	jobs := append([]*scheduled(nil), s.jobs...)
	s.mu.Unlock()
	var first error
	for _, j := range jobs {
		at := s.now()
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if at.Before(j.next) {
			continue
		}
		j.next = at.Add(j.Every)
		if err := s.run(ctx, j, at); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// run runs one job, recovering a panic as an error.
func (s *Scheduler) run(ctx context.Context, j *scheduled, at time.Time) (err error) {
	start := s.now()
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("job %s panicked: %v", j.Name, r)
			s.log.Error("job panicked", slog.String("job", j.Name), slog.Any("panic", r), slog.String("stack", string(debug.Stack())))
		}
		lvl, outcome := slog.LevelInfo, "ok"
		if err != nil {
			lvl, outcome = slog.LevelWarn, err.Error()
		}
		s.log.LogAttrs(ctx, lvl, "job", slog.String("job", j.Name), slog.String("outcome", outcome),
			slog.Int64("duration_ms", s.now().Sub(start).Milliseconds()))
	}()
	return j.Run(ctx, at)
}

// Run runs due jobs at once and then every minute until ctx is done.
func (s *Scheduler) Run(ctx context.Context) {
	_ = s.RunDue(ctx)
	t := time.NewTicker(s.tick)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = s.RunDue(ctx)
		}
	}
}
