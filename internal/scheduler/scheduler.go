// Package scheduler runs team events from a single minute ticker.
//
// Each team stores nextRunAt (UTC) and a cursor. A tick loads teams with nextRunAt <= now,
// runs every event between cursor and now once (job_runs guards against repeats after a
// restart), skips missed events that no longer make sense, then stores the next run time.
package scheduler

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"taskbot/internal/domain/team"
	"taskbot/internal/platform/clock"
	"taskbot/internal/usecase/ports"
)

// Runner executes one event of one team.
type Runner interface {
	Run(ctx context.Context, t *team.Team, ev team.Event) error
}

// RunnerFunc adapts a function.
type RunnerFunc func(ctx context.Context, t *team.Team, ev team.Event) error

// Run implements Runner.
func (f RunnerFunc) Run(ctx context.Context, t *team.Team, ev team.Event) error { return f(ctx, t, ev) }

// Scheduler ticks and dispatches events.
type Scheduler struct {
	st     ports.Store
	clock  clock.Clock
	runner Runner
	log    *slog.Logger
	batch  int
	// OnError is called for event failures (alerting). Optional.
	OnError func(err error)
}

// New creates a scheduler.
func New(st ports.Store, c clock.Clock, r Runner, log *slog.Logger, batch int) *Scheduler {
	return &Scheduler{st: st, clock: c, runner: r, log: log, batch: batch}
}

// Loop ticks every interval until ctx is done. isLeader is checked before each tick.
func (s *Scheduler) Loop(ctx context.Context, every time.Duration, isLeader func() bool) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if isLeader == nil || isLeader() {
			if err := s.Tick(ctx); err != nil && ctx.Err() == nil {
				s.log.Error("scheduler tick", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick processes all due teams once. It loops while full batches come back.
func (s *Scheduler) Tick(ctx context.Context) error {
	for {
		now := s.clock.Now()
		teams, err := s.st.DueTeams(ctx, now, s.batch)
		if err != nil {
			return err
		}
		for _, t := range teams {
			if err := s.process(ctx, t, now); err != nil {
				s.log.Error("team events", "team", t.ID, "err", err)
				if s.OnError != nil {
					s.OnError(fmt.Errorf("team %s: %w", t.ID, err))
				}
			}
		}
		if len(teams) < s.batch {
			return nil
		}
	}
}

func (s *Scheduler) process(ctx context.Context, t *team.Team, now time.Time) error {
	from := t.Cursor
	if from.IsZero() || now.Sub(from) > 72*time.Hour {
		from = now.Add(-72 * time.Hour) // never replay more than three days
	}
	var firstErr error
	for _, ev := range t.EventsBetween(from, now) {
		if !t.StillMeaningful(ev, now) {
			s.log.Info("skip stale event", "team", t.ID, "kind", ev.Kind, "date", ev.Date)
			continue
		}
		claimed, err := s.st.ClaimJob(ctx, t.ID, ev.Key(), ev.Date)
		if err != nil {
			return err
		}
		if !claimed {
			continue
		}
		start := time.Now()
		if err := s.runner.Run(ctx, t, ev); err != nil {
			// leave the job unfinished so the next tick retries; outbox dedup avoids repeats
			s.log.Error("event failed", "team", t.ID, "kind", ev.Kind, "date", ev.Date, "err", err)
			if firstErr == nil {
				firstErr = err
			}
			return s.st.SetTeamRun(ctx, t.ID, ev.At.Add(-time.Second), now.Add(time.Minute))
		}
		if err := s.st.FinishJob(ctx, t.ID, ev.Key(), ev.Date); err != nil {
			return err
		}
		s.log.Info("event done", "team", t.ID, "kind", ev.Key(), "date", ev.Date, "ms", time.Since(start).Milliseconds())
	}
	next := now.Add(24 * time.Hour)
	if ev, ok := t.NextEventAfter(now); ok {
		next = ev.At
	}
	if err := s.st.SetTeamRun(ctx, t.ID, now, next); err != nil {
		return err
	}
	return firstErr
}
