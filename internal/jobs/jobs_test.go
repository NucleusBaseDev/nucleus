package jobs

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"strings"
	"testing"
	"time"
)

func TestRunDueRunsEachJobOnItsIntervalOneAtATime(t *testing.T) {
	s := New(nil)
	clock := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	var order []string
	running := 0
	job := func(name string, err error) func(context.Context, time.Time) error {
		return func(context.Context, time.Time) error {
			running++
			if running != 1 {
				t.Fatalf("%s ran alongside another job", name)
			}
			order = append(order, name)
			running--
			return err
		}
	}
	boom := errors.New("boom")
	s.Register(Job{Name: "a", Every: time.Hour, Run: job("a", boom)})
	s.Register(Job{Name: "b", Every: 2 * time.Hour, Run: job("b", nil)})
	s.Register(Job{Name: "c", Every: time.Hour, Run: func(context.Context, time.Time) error { panic("crash") }})

	// At start every job runs; a failing or panicking job does not stop the others.
	if err := s.RunDue(context.Background()); !errors.Is(err, boom) {
		t.Fatalf("err = %v", err)
	}
	if len(order) != 2 || order[0] != "a" || order[1] != "b" {
		t.Fatalf("order = %v", order)
	}
	// Nothing is due a minute later.
	clock = clock.Add(time.Minute)
	_ = s.RunDue(context.Background())
	if len(order) != 2 {
		t.Fatalf("ran early: %v", order)
	}
	// After an hour only the hourly jobs run.
	clock = clock.Add(time.Hour)
	_ = s.RunDue(context.Background())
	if len(order) != 3 || order[2] != "a" {
		t.Fatalf("order = %v", order)
	}
}

func TestRegisterRefusesDuplicates(t *testing.T) {
	s := New(nil)
	s.Register(Job{Name: "a", Every: time.Hour, Run: func(context.Context, time.Time) error { return nil }})
	defer func() {
		if recover() == nil {
			t.Fatal("no panic")
		}
	}()
	s.Register(Job{Name: "a", Every: time.Hour, Run: func(context.Context, time.Time) error { return nil }})
}

func TestPanickingJobIsLoggedAndRescheduled(t *testing.T) {
	var logs bytes.Buffer
	s := New(slog.New(slog.NewJSONHandler(&logs, nil)))
	clock := time.Date(2026, 11, 27, 12, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	runs := 0
	s.Register(Job{Name: "crashy", Every: time.Hour, Run: func(context.Context, time.Time) error { runs++; panic("crash") }})
	if err := s.RunDue(context.Background()); err == nil || !strings.Contains(err.Error(), "panicked") {
		t.Fatalf("err = %v", err)
	}
	if !strings.Contains(logs.String(), `"msg":"job panicked"`) || !strings.Contains(logs.String(), `"job":"crashy"`) || !strings.Contains(logs.String(), `"stack"`) {
		t.Fatalf("logs = %s", logs.String())
	}
	clock = clock.Add(time.Hour)
	_ = s.RunDue(context.Background())
	if runs != 2 {
		t.Fatalf("runs = %d, want 2 (rescheduled after the panic)", runs)
	}
}
