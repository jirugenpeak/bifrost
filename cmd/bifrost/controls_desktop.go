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
		var reportArrangement func(*arrangementSession)
		if role == "source" {
			reportArrangement = addArrangementMenu(ctx)
		}
		addPairingMenu(ctx, role == "receive")
		quit := systray.AddMenuItem("Quit Bifrost", "")
		// onReady must return so the native event loop can display the menu.
		go func() {
			runControls(ctx, resume.ClickedCh, pause.ClickedCh, quit.ClickedCh,
				func(state string, canResume, canPause bool) {
					status.SetTitle(state)
					systray.SetTooltip("Bifrost: " + state)
					setMenuEnabled(resume, canResume)
					setMenuEnabled(pause, canPause)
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
						session = context.WithValue(session, arrangementReporterKey{}, reportArrangement)
					}
					return connectWithFlags(session, role, "bifrost controls", args, true)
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

func addArrangementMenu(ctx context.Context) func(*arrangementSession) {
	item := systray.AddMenuItem("Arrange Displays", "Choose how the pointer crosses between displays")
	item.Disable()
	var current atomic.Pointer[arrangementSession]
	go func() {
		var closePreview context.CancelFunc
		for {
			select {
			case <-ctx.Done():
				return
			case <-item.ClickedCh:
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

func addPairingMenu(ctx context.Context, windows bool) {
	item := systray.AddMenuItem("Pair a Computer", "Approve a new Bifrost pairing on both computers")
	go func() {
		for {
			select {
			case <-ctx.Done():
				return
			case <-item.ClickedCh:
				item.Disable()
				err := pairComputer(ctx, windows, "", item.SetTitle)
				if err != nil {
					fmt.Fprintln(os.Stderr, "Bifrost pairing:", err)
					item.SetTitle("Pair a Computer (check log)")
				} else {
					item.SetTitle("Paired. Choose Resume")
				}
				item.Enable()
			}
		}
	}()
}
