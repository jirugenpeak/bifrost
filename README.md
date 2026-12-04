# Bifrost

**Use your Mac’s trackpad and keyboard on a nearby Windows PC.**

Put the computers side by side, then push your Mac cursor past the edge of its screen. The cursor appears on Windows, and you can click, drag, scroll, and type there. Move the pointer back across the edge to return to the Mac. Both computers keep their own desktop, apps, and displays.

## What works today

- **Pointer and keyboard handoff.** Connect the left, right, top, or bottom edge. Press **Esc** on the Mac to end a session immediately.
- **Local discovery.** Once paired, the laptops find each other on the LAN. Use the Mac menu bar and Windows tray to see connection status or pause sharing.
- **Display arrangement.** Choose one screen per computer and set where their edges connect. Use the visual arranger on the Mac to adjust the crossing.
- **Optional clipboard sync.** Copy plain text on either computer and paste on the other.
- **Start at sign-in.** Install a per-user login item on either computer if you want Bifrost available in the background.

Bifrost currently builds from source. For first-time setup, compare a pairing code and approve it on both computers. The Mac display arranger opens from the Bifrost menu once Windows is connected.

## Quick start

You’ll need an Apple Silicon Mac with Xcode Command Line Tools, a Windows 10 (1703 or newer) or Windows 11 PC, and a local network that allows the two computers to communicate. Install Go 1.27 or newer on both.

### 1. Build on both computers

**Mac Terminal**

```sh
git clone https://github.com/jirugenpeak/bifrost.git
cd bifrost
mkdir -p bin
CGO_ENABLED=1 go build -o bin/bifrost ./cmd/bifrost
```

**Windows PowerShell**

```powershell
git clone https://github.com/jirugenpeak/bifrost.git
cd bifrost
New-Item -ItemType Directory -Force bin | Out-Null
go build -o bin/bifrost.exe ./cmd/bifrost
```

### 2. Grant access and pair

On Windows, run the [one-time firewall installer](docs/setup.md#windows-firewall-setup) to allow Bifrost on trusted Private networks. Include `-Discovery` to allow automatic discovery.

On the Mac, grant Bifrost access in **System Settings → Privacy & Security → Accessibility** or **Device Control and Data Access**, depending on your macOS version. Start the desktop controls below, then choose **Pair a Computer** on Windows and on the Mac. Compare the full code before approving on both. See the [pairing guide](docs/setup.md#pair-the-two-computers) for the steps and the direct connection fallback. The guide also explains [Windows Firewall and Mac permissions](docs/setup.md#permissions).

### 3. Start sharing

Run Windows first, then the Mac.

```powershell
.\bin\bifrost.exe controls
```

```sh
./bin/bifrost controls
```

Once the pairing is saved, choose **Resume** on Windows and then on the Mac if sharing is paused. Accept the connection prompt on the Mac and push the cursor past the **left** edge. Use **Pause** or **Quit Bifrost** in the menu bar or tray to stop sharing. Windows may place the tray icon under **Show hidden icons**.

Keyboard sharing is on in desktop controls. Command+A/C/V/X/L map to their Ctrl equivalents while you’re on Windows. Command+A selects all in the active app, and Command+L focuses the address bar in a Windows browser. Windows uses its own keyboard layout. Use `--keyboard=false` on both laptops for pointer-only sharing, or `--mac-shortcuts=false` on the Mac to disable those remappings.

## Clipboard

Launch the desktop controls with `--clipboard` on both laptops. Once you see **Clipboard Sync On** in the Bifrost menu, copy plain text on either computer and paste it on the other. A new copy replaces the other laptop’s clipboard shortly afterward.

Sync starts with your next copy after connecting and stops when you pause or disconnect. Bifrost syncs up to 32 KiB of UTF-8 text and skips data marked sensitive by the copying app. It uses the authenticated connection and keeps no clipboard history. Allow pasteboard access if macOS asks for it. Use a build with automatic clipboard support on both laptops.

## Setup and troubleshooting

- [Choose an external display or a different crossing edge](docs/setup.md#use-an-external-display)
- [Start Bifrost at sign-in](docs/setup.md#start-bifrost-when-you-sign-in)
- [Fix LAN discovery](docs/setup.md#when-discovery-cant-find-windows) or [connect by IP](docs/setup.md#connect-by-ip-when-discovery-is-unavailable)
- [Compatibility and permissions](docs/setup.md#compatibility)
- [Test input on each laptop](docs/setup.md#troubleshoot-input-with-the-native-probes)

## Development

Run `go test ./...` and `go vet ./...`. CI builds and tests on macOS and Windows. The [release guide](docs/release.md) covers preview archives, signing, and notarization. Use the [two-laptop checklist](docs/testing.md) to verify handoff, clipboard transfer, and recovery on real hardware.

Bifrost is open source under the [MIT license](LICENSE).
