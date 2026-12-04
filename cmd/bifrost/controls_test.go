package main

import (
	"context"
	"testing"
	"time"
)

func TestControlsStartPausedForSetup(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	rendered, ran := false, false
	runControls(ctx, nil, nil, nil, false, func(status string, canResume, canPause bool) {
		rendered = status == "Paused" && canResume && !canPause
		cancel()
	}, func(context.Context) error {
		ran = true
		return nil
	})
	if !rendered || ran {
		t.Fatalf("expected a paused setup before starting a session, rendered=%t started=%t", rendered, ran)
	}
}

func TestControlsWaitForCleanup(t *testing.T) {
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()

	resume := make(chan struct{}, 1)
	pause := make(chan struct{}, 1)
	quit := make(chan struct{}, 1)
	cleanup := make(chan struct{}, 1)
	done := make(chan struct{})

	type menu struct {
		status              string
		canResume, canPause bool
	}
	states := make(chan menu, 8)

	go func() {
		defer close(done)
		runControls(ctx, resume, pause, quit, true, func(status string, canResume, canPause bool) {
			states <- menu{status, canResume, canPause}
		}, func(session context.Context) error {
			reportStatus(session, "Connected")
			<-session.Done()
			select {
			case <-cleanup:
			case <-ctx.Done():
			}
			return nil
		})
	}()

	expect := func(want menu) {
		t.Helper()
		select {
		case got := <-states:
			if got != want {
				t.Fatalf("menu = %+v, want %+v", got, want)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for %+v", want)
		}
	}

	expect(menu{"Starting", false, true})
	expect(menu{"Connected", false, true})
	pause <- struct{}{}
	expect(menu{"Pausing", false, false})
	cleanup <- struct{}{}
	expect(menu{"Paused", true, false})

	resume <- struct{}{}
	expect(menu{"Starting", false, true})
	expect(menu{"Connected", false, true})
	quit <- struct{}{}
	cleanup <- struct{}{}
	select {
	case <-done:
	case <-ctx.Done():
		t.Fatal("timed out quitting")
	}
}
