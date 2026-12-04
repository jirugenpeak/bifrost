//go:build (darwin && cgo) || windows

package main

import (
	"context"
	_ "embed"
	"fmt"
	"os"
	"runtime"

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
		sendClipboard := systray.AddMenuItem("Send Clipboard", "Send plain text to the paired laptop")
		sendClipboard.Disable()
		menu := clipboardMenu{setLive: func(live bool) {
			setMenuEnabled(sendClipboard, live)
		}}
		go func() {
			for {
				select {
				case <-ctx.Done():
					return
				case <-sendClipboard.ClickedCh:
					if err := menu.sendCurrent(); err != nil {
						fmt.Fprintln(os.Stderr, "Bifrost clipboard:", err)
					}
				}
			}
		}()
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
					session = context.WithValue(session, clipboardMenuKey{}, &menu)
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
