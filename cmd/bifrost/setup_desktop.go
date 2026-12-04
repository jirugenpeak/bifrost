//go:build (darwin && cgo) || windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"sync"

	"github.com/jirugenpeak/bifrost/internal/pairing"
)

type desktopPreferences struct {
	Keyboard  bool `json:"keyboard"`
	Clipboard bool `json:"clipboard"`
}

type desktopSetup struct {
	mu                  sync.Mutex
	path                string
	prefs               desktopPreferences
	status, message     string
	canResume, canPause bool
	canArrange          bool
	resume, pause       chan struct{}
	pair, arrange       chan struct{}
}

func desktopApp(ctx context.Context, args []string) error {
	path, err := pairing.DefaultIdentity()
	if err != nil {
		return err
	}
	setup := &desktopSetup{
		path:   filepath.Join(filepath.Dir(path), "desktop-settings.json"),
		prefs:  desktopPreferences{Keyboard: true},
		status: "Paused", canResume: true,
		resume: make(chan struct{}, 1), pause: make(chan struct{}, 1),
		pair: make(chan struct{}, 1), arrange: make(chan struct{}, 1),
	}
	data, err := os.ReadFile(setup.path)
	if err == nil {
		err = json.Unmarshal(data, &setup.prefs)
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		setup.prefs = desktopPreferences{Keyboard: true}
		setup.message = "Saved settings could not be read. Using defaults."
	}
	return runDesktop(ctx, args, setup)
}

func (s *desktopSetup) report(status string, canResume, canPause bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.canResume, s.canPause = status, canResume, canPause
}

func (s *desktopSetup) notice(message string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.message = message
}

func (s *desktopSetup) arrangementAvailable(available bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.canArrange = available
}

func (s *desktopSetup) arguments(overrides []string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string{
		"--keyboard=" + strconv.FormatBool(s.prefs.Keyboard),
		"--clipboard=" + strconv.FormatBool(s.prefs.Clipboard),
	}, overrides...)
}

func (s *desktopSetup) toggle(keyboard bool) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.prefs
	if keyboard {
		next.Keyboard = !next.Keyboard
	} else {
		next.Clipboard = !next.Clipboard
	}
	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	file, err := os.CreateTemp(dir, ".desktop-settings-*")
	if err != nil {
		return err
	}
	defer os.Remove(file.Name())
	err = json.NewEncoder(file).Encode(next)
	if err := errors.Join(err, file.Close()); err != nil {
		return err
	}
	if err := os.Rename(file.Name(), s.path); err != nil {
		return err
	}
	s.prefs = next
	s.message = "Settings take effect the next time you start sharing."
	return nil
}

func (s *desktopSetup) run(ctx context.Context, open <-chan struct{}) {
	for {
		s.show(ctx)
		select {
		case <-ctx.Done():
			return
		case <-open:
		}
	}
}

func (s *desktopSetup) show(ctx context.Context) {
	settings := false
	for ctx.Err() == nil {
		s.mu.Lock()
		title, status := "Bifrost", s.status
		if s.message != "" {
			status += "\n\n" + s.message
		}
		var choices []string
		if settings {
			title = "Bifrost Settings"
			choices = []string{
				settingLabel("Keyboard sharing", s.prefs.Keyboard),
				settingLabel("Clipboard sync", s.prefs.Clipboard),
			}
			if s.canArrange {
				choices = append(choices, "Arrange Displays")
			}
			if runtime.GOOS == "windows" {
				choices = append(choices, "Set Up Windows Firewall")
			}
			choices = append(choices, "Back")
		} else {
			if s.canResume {
				choices = append(choices, "Start Sharing")
			}
			if s.canPause {
				choices = append(choices, "Pause Sharing")
			}
			choices = append(choices, "Pair a Computer", "Settings")
		}
		s.mu.Unlock()

		action, err := showSetupWindow(ctx, title, status, choices)
		if err != nil {
			if ctx.Err() == nil {
				fmt.Fprintln(os.Stderr, "Bifrost setup:", err)
			}
			return
		}
		switch action {
		case "Settings", "Back":
			settings = !settings
		case "Start Sharing":
			s.enqueue(s.resume)
			return
		case "Pause Sharing":
			s.enqueue(s.pause)
			return
		case "Pair a Computer":
			s.enqueue(s.pair)
			return
		case "Arrange Displays":
			s.enqueue(s.arrange)
			return
		case "Set Up Windows Firewall":
			if err := openFirewallSetup(); err != nil {
				s.notice("Could not open firewall setup: " + err.Error())
			} else {
				return
			}
		default:
			if settings && len(choices) >= 2 && (action == choices[0] || action == choices[1]) {
				if err := s.toggle(action == choices[0]); err != nil {
					s.notice("Could not save settings: " + err.Error())
				}
			} else {
				return
			}
		}
	}
}

func settingLabel(label string, enabled bool) string {
	if enabled {
		return label + ": On"
	}
	return label + ": Off"
}

func (*desktopSetup) enqueue(ch chan struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func desktopEvents(ctx context.Context, menu, extra <-chan struct{}) <-chan struct{} {
	if extra == nil {
		return menu
	}
	events := make(chan struct{}, 1)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-menu:
			case <-extra:
			}
			select {
			case events <- struct{}{}:
			default:
			}
		}
	}()
	return events
}
