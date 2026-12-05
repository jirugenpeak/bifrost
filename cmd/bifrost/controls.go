package main

import (
	"context"
	"errors"
	"fmt"
	"os"
)

type statusObserverKey struct{}

func reportStatus(ctx context.Context, status string) {
	if report, ok := ctx.Value(statusObserverKey{}).(func(string)); ok {
		report(status)
	}
}

// runControls owns the session lifecycle. Stop requests cancel the active
// session and wait for input cleanup before enabling Resume or closing the UI.
func runControls(
	ctx context.Context,
	resume, pause, quit <-chan struct{},
	startImmediately bool,
	render func(status string, canResume, canPause bool),
	runSession func(context.Context) error,
) {
	var cancel context.CancelFunc
	var finished <-chan error
	stopping := false
	updates := make(chan string)

	start := func() {
		session, stop := context.WithCancel(ctx)
		cancel = stop
		done := make(chan error, 1)
		finished = done
		session = context.WithValue(session, statusObserverKey{}, func(status string) {
			select {
			case updates <- status:
			case <-session.Done():
			}
		})
		render("Starting", false, true)
		go func() {
			done <- runSession(session)
		}()
	}
	if startImmediately {
		start()
	} else {
		render("Paused", true, false)
	}
	for {
		select {
		case <-ctx.Done():
			if cancel != nil {
				cancel()
				<-finished
			}
			return
		case <-quit:
			if cancel != nil {
				cancel()
				<-finished
			}
			return
		case <-resume:
			if cancel != nil {
				continue
			}
			start()
		case <-pause:
			if cancel != nil && !stopping {
				stopping = true
				cancel()
				render("Pausing", false, false)
			}
		case status := <-updates:
			if !stopping {
				render(status, false, true)
			}
		case err := <-finished:
			cancel()
			cancel = nil
			finished = nil
			status := "Paused"
			if err != nil && !stopping && ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "Bifrost:", err)
				status = "Stopped (check log)"
				if errors.Is(err, errUnstableConnection) {
					status = "Windows connection dropped. Choose Resume to retry."
				}
			}
			stopping = false
			render(status, true, false)
		}
	}
}
