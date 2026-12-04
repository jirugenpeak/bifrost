# CursorBridge

CursorBridge shares a Mac mouse or trackpad with a Windows laptop on the same local network. Push past a screen edge to control Windows and cross back to control the Mac. Each computer keeps its own desktop.

This is a source-built v0.1 prototype. It supports one active display per laptop, four placements, pointer movement, left and right click, dragging within a desktop, and vertical scrolling. Press Escape while controlling Windows to end the session and regain local control.

The Mac cursor stays visible at the edge while Windows has control. This keeps cursor visibility independent of the lifetime of the source process.

## Build

Install Go 1.27 or later on both computers. Use an Apple Silicon Mac with Xcode Command Line Tools, and a Windows 10 or 11 PC with an interactive, standard-user desktop. Run the commands from a copy of this repository on each laptop.

macOS Terminal

```sh
xcode-select -p
# If the command above reports the tools are missing, run xcode-select --install.
mkdir -p bin
CGO_ENABLED=1 go build -o bin/cursorbridge ./cmd/cursorbridge
```

Windows PowerShell

```powershell
New-Item -ItemType Directory -Force bin | Out-Null
go build -o bin/cursorbridge.exe ./cmd/cursorbridge
```

## Permissions

- **macOS.** In **System Settings → Privacy & Security → Accessibility**, grant access to the source executable or the Terminal app if macOS attributes the permission request to Terminal. Restart CursorBridge after changing permissions. Check **Input Monitoring** if the event tap fails or Escape never reaches the probe. Keep the executable at a stable path while testing.
- **Windows.** Start the receiver from your signed-in desktop. If Windows Firewall blocks it, allow CursorBridge inbound TCP on port 47474 for the **Private** network profile and limit the rule to the local subnet. Use the Mac and Windows on a trusted Wi-Fi network that permits traffic between clients. Keep the receiver on the local network.

Windows input injection is limited to apps at the receiver’s integrity level or lower. Test with a regular app such as Notepad. Administrator prompts, the lock screen, and simultaneous use of the Windows mouse are outside this prototype’s scope. [Windows input restrictions](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput)

## Probe native input

Run these separately before pairing. Disconnect extra displays. Each probe works without the other laptop.

**Mac.** Open a harmless foreground app, such as a blank TextEdit document. Start the probe, focus that app, push past the right edge, and click. The app should receive no click during remote capture. Use a sufficiently large left swipe to cross back, then try a second crossing and press Escape. The probe reports crossings and left-button releases and stops after 20 seconds, restoring the local cursor.

```sh
./bin/cursorbridge probe
```

**Windows.** Choose a harmless target in a scratch window. Coordinates are pixels from the primary display’s upper-left corner. Enter the target coordinates when prompted, then focus the scratch window during the five-second countdown. The probe moves and clicks once. Ctrl+C in the terminal cancels the countdown.

```powershell
$TargetX = Read-Host "Target x in pixels"
$TargetY = Read-Host "Target y in pixels"
.\bin\cursorbridge.exe probe --x $TargetX --y $TargetY
```

## Pair and connect

Export a public certificate on each laptop. The identity file, which contains the private key, stays in your user configuration directory.

macOS

```sh
PAIR="$HOME/Library/Application Support/CursorBridge"
mkdir -p "$PAIR"
./bin/cursorbridge identity --out "$PAIR/mac-public.pem"
```

Windows

```powershell
$Pair = Join-Path $env:APPDATA CursorBridge
New-Item -ItemType Directory -Force $Pair | Out-Null
.\bin\cursorbridge.exe identity --out (Join-Path $Pair win-public.pem)
```

Copy `mac-public.pem` to the Windows configuration directory and `win-public.pem` to the Mac configuration directory. Compare the printed SHA-256 fingerprint of each imported certificate with the fingerprint shown when you generated it on the other laptop. Keep `identity.pem` private. The trust settings are the public certificate files passed with `--peer`.

macOS

```sh
./bin/cursorbridge fingerprint "$PAIR/win-public.pem"
```

Windows

```powershell
.\bin\cursorbridge.exe fingerprint (Join-Path $Pair mac-public.pem)
```

Find the Windows **Wi-Fi IPv4 Address** with `ipconfig`. Start the receiver first in PowerShell.

```powershell
ipconfig
$WindowsIP = Read-Host "Windows Wi-Fi IPv4 address"
.\bin\cursorbridge.exe receive --listen "${WindowsIP}:47474" --peer (Join-Path $Pair mac-public.pem)
```

Then start the source in macOS Terminal using the same Windows IPv4 address.

```sh
printf 'Windows Wi-Fi IPv4 address: '
read -r WINDOWS_IP
./bin/cursorbridge source --connect "$WINDOWS_IP:47474" --peer "$PAIR/win-public.pem" --side right
```

`--side` accepts `right`, `left`, `above`, or `below`, relative to the Mac. The cursor crosses after reaching that edge and continuing outward with all buttons up. Escape while on Windows stops the Mac source immediately. To share again, rerun the source command. Ctrl+C in either CursorBridge terminal ends that process.

## Manual two-laptop checklist

- [ ] Put Windows on the right. Cross at about 25%, 50%, and 75% of the Mac screen height. Check the entry height on Windows and the relative height on return.
- [ ] Click a harmless target on Windows once. Verify the Mac app gets no click. Try a right-click, vertical scroll, and a drag within Windows.
- [ ] Press Escape on the Mac while controlling Windows. Verify immediate Mac control and that Windows can click again.
- [ ] Connect again, hold a drag on Windows, and turn off Wi-Fi on either laptop. Verify that Mac control returns and the Windows receiver releases the held button after roughly one second. A release can drop the dragged item at its current position. Reconnect and verify no previous input repeats.
- [ ] Repeat at Windows display scaling above 100%. Then try the other placements.

## Development

`internal/handoff` owns screen geometry and button state. `internal/wire` carries ordered input over TLS and coalesces consecutive motion. `internal/pairing` establishes mutual TLS with the imported certificates. `internal/platform` contains the Core Graphics and Win32 adapters.

Run `go test ./...` and `go vet ./...`. The GitHub Actions workflow builds and tests on macOS and Windows. Native trackpad capture, Windows desktop injection, and behavior on a real Wi-Fi link need the physical checklist. The receiver can release its injected buttons when a connection ends while it is running. If the receiver itself is force-quit while dragging, use the Windows trackpad to recover and restart the receiver.

MIT license. See [LICENSE](LICENSE).
