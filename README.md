# Bifrost

Bifrost shares a Mac mouse or trackpad with a Windows laptop on the same local network. Push past a screen edge to control Windows and cross back to control the Mac. Each computer keeps its own desktop.

This is a source-built prototype. It supports one selected display per laptop, four placements, pointer movement, left and right click, dragging within a desktop, and vertical scrolling. The Windows desktop sits to the **left** of the Mac by default. Press Escape while controlling Windows to end the session and regain local control.

The Mac cursor stays visible at the edge while Windows has control. This keeps cursor visibility independent of the lifetime of the source process.

## Build

Install Go 1.27 or later on both computers. Use an Apple Silicon Mac with Xcode Command Line Tools, and a Windows 10 or 11 PC with an interactive, standard-user desktop. Run the commands from a copy of this repository on each laptop.

macOS Terminal

```sh
xcode-select -p
# If the command above reports the tools are missing, run xcode-select --install.
mkdir -p bin
CGO_ENABLED=1 go build -o bin/bifrost ./cmd/bifrost
```

Windows PowerShell

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
go build -o bin/bifrost.exe ./cmd/bifrost
```

## Permissions

- **macOS.** In **System Settings → Privacy & Security → Device Control and Data Access** (**Accessibility** on earlier macOS versions), grant access to the source executable or the Terminal app if macOS attributes the permission request to Terminal. Quit and reopen Terminal after changing its permission. Check **Input Monitoring** if the event tap fails or Escape never reaches the probe. Keep the executable at a stable path while testing.
- **Windows.** Start the receiver from a visible PowerShell window on your signed-in desktop. Use a trusted Wi-Fi network that permits traffic between clients. If Windows Firewall blocks Bifrost, allow the executable inbound TCP on port 47474 on the **Private** profile and limit the rule to the Mac’s address or a trusted local subnet. Discovery uses UDP 5353 on that network and may need its own Private-profile rule. The commands leave Windows Firewall settings in your control.

Windows input injection is limited to apps at the receiver’s integrity level or lower. Test with a regular app such as Notepad. Administrator prompts, the lock screen, and simultaneous use of the Windows mouse are outside this prototype’s scope. [Windows input restrictions](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput)

## Probe native input

Run these separately before pairing. The primary display is used by default. Each probe works without the other laptop.

**Mac.** Open a harmless foreground app, such as a blank TextEdit document. Start the probe, focus that app, push past the left edge, and click. The app should receive no click during remote capture. Use a sufficiently large right swipe to cross back, then try a second crossing and press Escape. The probe reports crossings and left-button releases and stops after 20 seconds, restoring the local cursor.

```sh
./bin/bifrost probe
```

**Windows.** Choose a harmless target in a scratch window. Coordinates are pixels from the selected display’s upper-left corner. Use `--display ID` to test another display. Enter the target coordinates when prompted, then focus the scratch window during the five-second countdown. The probe moves and clicks once. Ctrl+C in the terminal cancels the countdown.

```powershell
$TargetX = Read-Host "Target x in pixels"
$TargetY = Read-Host "Target y in pixels"
.\bin\bifrost.exe probe --x $TargetX --y $TargetY
```

## Pair and connect

Export a public certificate on each laptop. The identity file, which contains the private key, stays in your user configuration directory.

macOS

```sh
PAIR="$HOME/Library/Application Support/Bifrost"
mkdir -p "$PAIR"
./bin/bifrost identity --out "$PAIR/mac-public.pem"
```

Windows

```powershell
$Pair = Join-Path $env:APPDATA Bifrost
New-Item -ItemType Directory -Force $Pair | Out-Null
.\bin\bifrost.exe identity --out (Join-Path $Pair win-public.pem)
```

Copy `mac-public.pem` to the Windows configuration directory and `win-public.pem` to the Mac configuration directory. Compare the printed SHA-256 fingerprint of each imported certificate with the fingerprint shown when you generated it on the other laptop. Keep `identity.pem` private. The trust settings are the public certificate files passed with `--peer`.

macOS

```sh
./bin/bifrost fingerprint "$PAIR/win-public.pem"
```

Windows

```powershell
.\bin\bifrost.exe fingerprint (Join-Path $Pair mac-public.pem)
```

### Find the paired receiver automatically

Start Windows in PowerShell.

```powershell
.\bin\bifrost.exe receive
```

Start the Mac source in Terminal.

```sh
./bin/bifrost source
```

Keep both commands running. Windows advertises its current address with **mDNS** and the Mac looks for the saved pairing. After the receiver authenticates, macOS asks whether to share the pointer. Choose **Share Pointer** and push past the Mac’s left edge. If you choose **Not Now**, discovery keeps waiting and asks again after the receiver disappears and returns. Both commands can be started before the laptops join the same network. They run in the foreground and stay available while the terminals remain open.

By default, the receiver uses the Windows adapter named **Wi-Fi** for discovery, or the single eligible IPv4 interface. If Windows reports multiple interfaces, pass the desired adapter name with `receive --interface "Wi-Fi 2"`. Existing pairing files work without copying them again. The listener refreshes its advertised IP after a network change.

### Connect by IP when discovery is unavailable

Some hotspots or networks block multicast discovery. Find the Windows **Wi-Fi IPv4 Address** with `ipconfig` and use the direct connection. Start the receiver first in PowerShell.

```powershell
ipconfig
$WindowsIP = Read-Host "Windows Wi-Fi IPv4 address"
.\bin\bifrost.exe receive --listen "${WindowsIP}:47474" --no-discovery
```

Then start the source in macOS Terminal using the same Windows IPv4 address.

```sh
printf 'Windows Wi-Fi IPv4 address: '
read -r WINDOWS_IP
./bin/bifrost source --connect "$WINDOWS_IP:47474"
```

`--side` accepts `left`, `right`, `above`, or `below`, relative to the Mac. The cursor crosses after reaching that edge and continuing outward with all buttons up. Escape while on Windows stops the Mac source immediately. To share again, rerun the source command. Ctrl+C in either Bifrost terminal ends that process.

## Use an external display

Bifrost connects one selected display on the Mac to one selected display on Windows. Both use their primary display by default. Run `displays` on each laptop to see the IDs, sizes, and desktop origins. Use the ID printed on each laptop locally.

macOS

```sh
./bin/bifrost displays
printf 'Mac display ID: '
read -r MAC_DISPLAY
./bin/bifrost controls --display "$MAC_DISPLAY" --side left
```

Windows

```powershell
.\bin\bifrost.exe displays
$Display = Read-Host 'Windows display ID'
.\bin\bifrost.exe controls --display $Display
```

Quit existing Bifrost sessions before starting these commands. `--display` also works with `source` and `receive`. `--side` places the selected Windows display relative to the selected Mac display. Use an exposed edge of the Mac display. Parts of an edge that lead to another Mac display keep their normal local behavior. Bifrost maps the crossing to the same relative position on the Windows edge even when the displays have different sizes. If you unplug or rearrange a display, check `displays` and resume or restart with the appropriate ID.

## Share the keyboard

Keyboard sharing is optional. Build the same current version on both laptops and add `--keyboard` to both commands. Your saved certificates and firewall rules still apply.

```powershell
.\bin\bifrost.exe receive --keyboard
```

```sh
./bin/bifrost source --keyboard
```

Choose **Share Input** in the discovery prompt. For a direct connection, append `--keyboard` to the existing `source --connect` command and to the Windows receiver command.

Supported keys follow the pointer. Keep buttons and supported keys released when crossing an edge. The Windows keyboard layout determines the characters typed. Mac **Control** acts as Windows **Ctrl**, **Option** as **Alt**, and **Command** as the **Windows** key. Use **Control+C** for a Windows copy shortcut. Escape stays on the Mac and stops sharing. The Windows receiver releases keys that Bifrost held when the connection ends.

On the Mac, add `--mac-shortcuts` to `source --keyboard` to use Command+C, Command+V, Command+X, and Command+L in Windows apps. In a Windows browser, Command+L focuses the address bar. Other Command shortcuts still use the Windows key. This works with automatic discovery and direct connections.

This first pass covers ANSI letters, numbers, punctuation, editing and navigation keys, F1–F12, and left and right modifiers. Caps Lock, Fn, and media keys stay on the Mac. ISO- and JIS-specific key positions are outside this first version. Bifrost forwards key positions over the paired connection and keeps no keystroke history.

## Menu bar and tray

After pairing, close any running `source` and `receive` processes. Run the desktop controls from the same repository folders.

macOS

```sh
./bin/bifrost controls
```

Windows

```powershell
.\bin\bifrost.exe controls
```

Open the Bifrost menu-bar icon on the Mac or the notification-area icon on Windows. Windows may place it under **Show hidden icons**. Windows listens and the Mac discovers it as soon as the controls start. Approve the macOS prompt to begin sharing. Keyboard sharing is enabled on both machines, and the Mac maps Command+C/V/X/L to Ctrl+C/V/X/L. Use `--keyboard=false` on both machines for pointer-only sharing, or `--mac-shortcuts=false` on the Mac to keep the original modifier mapping. `controls` accepts the same options as `source` on the Mac and `receive` on Windows.

**Pause** and **Quit Bifrost** end sharing and restore local input. If the Mac approval dialog is still open, dismiss it to finish pausing or quitting immediately. Escape while controlling Windows also stops the Mac session. Choose **Resume** on the Mac to share again. If Wi-Fi drops, a resumed Mac returns to discovery and asks before sharing again. Keep the launch terminals open when running the command manually.

### Start Bifrost when you sign in

After building Bifrost, run the installer once from the repository directory. It uses your existing build and pairing files. Keep the checkout and executable at the same path.

macOS

```sh
./scripts/install-mac-login.sh
```

The installer registers a per-user LaunchAgent for the next login. The background process needs Accessibility access for the Bifrost executable itself. In **System Settings → Privacy & Security**, add `bin/bifrost` from your checkout to the Accessibility or Device Control list. A permission granted only to Terminal does not cover the login process. If the app shows **Stopped (check log)**, see `~/Library/Logs/Bifrost/error.log`. To disable login startup, remove `~/Library/LaunchAgents/io.github.jirugenpeak.bifrost.plist` and use **Quit Bifrost**.

Windows

```powershell
.\scripts\install-windows-login.ps1
```

The installer adds a shortcut to your user Startup folder and runs the receiver in the background at your next sign-in. It uses the same executable as your existing firewall rule. Logs are in `%LOCALAPPDATA%\Bifrost\Logs`. To disable startup, open `shell:startup`, remove the **Bifrost** shortcut, and use **Quit Bifrost**.

## Send clipboard text

Start the desktop controls with clipboard sharing enabled on both laptops.

```sh
./bin/bifrost controls --clipboard
```

```powershell
.\bin\bifrost.exe controls --clipboard
```

After the Mac approves the connection, copy text on either laptop and choose **Send Clipboard** from that laptop’s Bifrost menu. Paste on the other laptop. This replaces the destination clipboard with the text you sent. It sends up to 32 KiB of UTF-8 text per action. Clipboard data marked sensitive by the copying app is skipped. Images and files stay on the device where you copied them.

Each transfer goes over the existing authenticated connection. Bifrost only reads the clipboard when you select **Send Clipboard**, and keeps no clipboard history. If either laptop omits `--clipboard` or runs an older build, the menu action stays disabled and input sharing remains available.

## Manual two-laptop checklist

- [ ] Put Windows on the left. Start both commands without an IP, approve the macOS prompt, and cross at about 25%, 50%, and 75% of the Mac screen height. Check the entry height on Windows and the relative height on return.
- [ ] Click a harmless target on Windows once. Verify the Mac app gets no click. Try a right-click, vertical scroll, and a drag within Windows.
- [ ] Press Escape on the Mac while controlling Windows. Verify immediate Mac control and that Windows can click again.
- [ ] Connect again, hold a drag on Windows, and turn off Wi-Fi on either laptop. Verify that Mac control returns and the Windows receiver releases the held button after roughly one second. A release can drop the dragged item at its current position. Reconnect and verify no previous input repeats.
- [ ] With `controls` on both laptops, check the waiting, connected, and paused states. Pause on either side and verify input returns to the Mac. Resume, then sleep and wake Windows or change its Wi-Fi address to check rediscovery without typing an IP.
- [ ] Select an external display with a negative desktop origin on either laptop. Cross at three heights, click a harmless Windows target, and cross back. Check that the pointer can still cross a shared seam between two Mac displays locally.
- [ ] Repeat at Windows display scaling above 100%. Then try the other placements.
- [ ] With `--keyboard` enabled on both machines, type into Windows Notepad, then try Shift, both Ctrl keys, and the arrow keys. Verify the Mac foreground app receives the supported keys only while the pointer is local. Hold Shift and cut Wi-Fi, then type on the Windows keyboard to check that Shift was released.
- [ ] Enable clipboard sharing on both laptops. Send a short Unicode sample in each direction and paste it in a scratch document. Copy another line without selecting **Send Clipboard** and verify the other laptop’s clipboard stays as it was.

## Development

`internal/handoff` owns screen geometry and button state. `internal/wire` carries ordered input over TLS and coalesces consecutive motion. `internal/pairing` establishes mutual TLS with the imported certificates. `internal/platform` contains the Core Graphics and Win32 adapters.

Run `go test ./...` and `go vet ./...`. The GitHub Actions workflow builds and tests on macOS and Windows. Native trackpad capture, Windows desktop injection, and behavior on a real Wi-Fi link need the physical checklist. The receiver can release its injected buttons when a connection ends while it is running. If the receiver itself is force-quit while dragging, use the Windows trackpad to recover and restart the receiver.

MIT license. See [LICENSE](LICENSE).
