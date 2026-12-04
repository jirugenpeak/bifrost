//go:build (darwin && cgo) || windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"runtime"
	"sync/atomic"

	"fyne.io/systray"

	"github.com/jirugenpeak/bifrost/internal/platform"
)

//go:embed icons/menu.png
var menuIcon []byte

//go:embed icons/tray.ico
var trayIcon []byte

func controls(ctx context.Context, args []string) error {
	return runDesktop(ctx, args, nil)
}

func runDesktop(ctx context.Context, args []string, setup *desktopSetup) error {
	role := "receive"
	if runtime.GOOS == "darwin" {
		role = "source"
	}
	if len(args) == 1 && (args[0] == "--help" || args[0] == "-h") {
		return connectWithFlags(ctx, role, "bifrost controls", args, true)
	}
	if role == "receive" {
		if err := platform.PrepareReceiver(); err != nil {
			return err
		}
	}
	systray.Run(func() {
		systray.SetTemplateIcon(menuIcon, trayIcon)
		status := systray.AddMenuItem("Starting", "")
		status.Disable()
		systray.AddSeparator()
		resume := systray.AddMenuItem("Resume", "Start discovery or listening")
		pause := systray.AddMenuItem("Pause", "End sharing until you resume")
		resume.Disable()
		clipboardStatus := systray.AddMenuItem("Clipboard Sync Off", "")
		clipboardStatus.Disable()
		resumeEvents, pauseEvents := (<-chan struct{})(resume.ClickedCh), (<-chan struct{})(pause.ClickedCh)
		var setupPair, setupArrange <-chan struct{}
		if setup != nil {
			item := systray.AddMenuItem("Open Bifrost", "Open the setup window")
			go setup.run(ctx, item.ClickedCh)
			resumeEvents = desktopEvents(ctx, resumeEvents, setup.resume)
			pauseEvents = desktopEvents(ctx, pauseEvents, setup.pause)
			setupPair, setupArrange = setup.pair, setup.arrange
		}
		var reportArrangement func(*arrangementSession)
		if role == "source" {
			reportArrangement = addArrangementMenu(ctx, setupArrange)
		}
		addPairingMenu(ctx, role == "receive", setupPair, setup)
		quit := systray.AddMenuItem("Quit Bifrost", "")
		// onReady must return so the native event loop can display the menu.
		go func() {
			runControls(ctx, resumeEvents, pauseEvents, quit.ClickedCh, setup == nil,
				func(state string, canResume, canPause bool) {
					status.SetTitle(state)
					systray.SetTooltip("Bifrost: " + state)
					setMenuEnabled(resume, canResume)
					setMenuEnabled(pause, canPause)
					if setup != nil {
						setup.report(state, canResume, canPause)
					}
				},
				func(session context.Context) error {
					session = context.WithValue(session, clipboardStatusKey{}, func(live bool) {
						title := "Clipboard Sync Off"
						if live {
							title = "Clipboard Sync On"
						}
						clipboardStatus.SetTitle(title)
					})
					if reportArrangement != nil {
						session = context.WithValue(session, arrangementReporterKey{}, func(arrangement *arrangementSession) {
							reportArrangement(arrangement)
							if setup != nil {
								setup.arrangementAvailable(arrangement != nil)
							}
						})
					}
					sessionArgs := args
					if setup != nil {
						sessionArgs = setup.arguments(args)
					}
					return connectWithFlags(session, role, "bifrost controls", sessionArgs, true)
				})
			systray.Quit()
		}()
	}, nil)
	return nil
}

func setMenuEnabled(item *systray.MenuItem, enabled bool) {
	if enabled {
		item.Enable()
	} else {
		item.Disable()
	}
}

func addArrangementMenu(ctx context.Context, extra <-chan struct{}) func(*arrangementSession) {
	item := systray.AddMenuItem("Arrange Displays", "Choose how the pointer crosses between displays")
	item.Disable()
	var current atomic.Pointer[arrangementSession]
	clicks := desktopEvents(ctx, item.ClickedCh, extra)
	go func() {
		var closePreview context.CancelFunc
		for {
			select {
			case <-ctx.Done():
				return
			case <-clicks:
				session := current.Load()
				if session == nil {
					continue
				}
				if closePreview != nil {
					closePreview()
				}
				preview, cancel := context.WithCancel(ctx)
				closePreview = cancel
				go func() {
					defer cancel()
					if err := openArranger(preview, *session); err != nil && preview.Err() == nil {
						fmt.Fprintln(os.Stderr, "Bifrost arranger:", err)
					}
				}()
			}
		}
	}()
	return func(session *arrangementSession) {
		current.Store(session)
		setMenuEnabled(item, session != nil)
	}
}

func addPairingMenu(ctx context.Context, windows bool, extra <-chan struct{}, setup *desktopSetup) {
	item := systray.AddMenuItem("Pair a Computer", "Approve a new Bifrost pairing on both computers")
	clicks := desktopEvents(ctx, item.ClickedCh, extra)
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-clicks:
				item.Disable()
				err := pairComputer(ctx, windows, "", item.SetTitle)
				if err != nil {
					fmt.Fprintln(os.Stderr, "Bifrost pairing:", err)
					item.SetTitle("Pair a Computer (check log)")
					if setup != nil {
						setup.notice("Pairing failed: " + err.Error())
					}
				} else {
					item.SetTitle("Paired. Choose Resume")
					if setup != nil {
						setup.notice("Paired. Choose Start Sharing if Bifrost is paused.")
					}
				}
				item.Enable()
			}
		}
	}()
}
