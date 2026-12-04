# Bifrost

**Use your Mac’s trackpad and keyboard on a nearby Windows PC.**

Put your Mac and Windows PC side by side. Push the Mac cursor past a screen edge to click, drag, scroll, or type on Windows. Cross back to return to the Mac. Each computer keeps its own apps and desktop.

- Pair once by comparing a code on both computers. Bifrost finds the paired PC on the local network.
- Use **Arrange Displays** in the Mac menu bar to select a Mac display and set where its edge connects to Windows.
- Optionally sync plain-text clipboard copies in both directions.
- Run Bifrost from the Mac menu bar and Windows tray, or start it automatically at sign-in.

## Try Bifrost

Bifrost runs on **Apple Silicon Macs** and **x64 Windows PCs**. Put both computers on a local network that lets them reach each other. See the [compatibility guide](docs/setup.md#compatibility) for platform details.

Open the latest successful `main` run in [GitHub Actions](https://github.com/jirugenpeak/bifrost/actions/workflows/ci.yml?query=branch%3Amain). Download the macOS and Windows ZIPs from **Artifacts** in the same run, then extract one on each computer. These are unsigned previews. You can also [build from source](#build-from-source).

### 1. Set up permissions

- **Windows.** Open **Bifrost.exe** from the extracted folder and choose **Settings → Set Up Windows Firewall**. Approve the one-time rules for the local subnet on trusted **Private** networks. [Windows firewall setup](docs/setup.md#windows-firewall-setup)
- **Mac.** Open **Bifrost.app** from the extracted folder. In **System Settings → Privacy & Security**, grant Bifrost access under **Accessibility** or **Device Control and Data Access**, depending on your macOS version. [Permissions guide](docs/setup.md#permissions)

### 2. Start Bifrost and pair

The setup window opens paused. If this is your first time, choose **Pair a Computer** on Windows first, then on the Mac. Compare the entire code and approve on both computers if it matches. [Pairing guide](docs/setup.md#pair-the-two-computers)

Choose **Start Sharing** on Windows, then on the Mac. The setup window closes and Bifrost stays in the tray or menu bar. Choose **Open Bifrost** there to see the status or change settings. On Windows, the icon may be under **Show hidden icons**. Use **Hide** to dismiss the setup window or **Quit Bifrost** to exit.

### 3. Share input

Accept the input-sharing prompt on the Mac and push the cursor past the **left** edge. Press **Esc** while controlling Windows to return to the Mac and end sharing. Choose **Resume** to connect again.

Keyboard sharing is enabled in desktop controls. While you’re on Windows, **Command+A/C/V/X/L** act as **Ctrl+A/C/V/X/L**. To switch Windows virtual desktops, press **Control+Command+←** or **Control+Command+→**. Use `--keyboard=false` on both computers for pointer-only sharing, or `--mac-shortcuts=false` on the Mac to turn off the Command remappings.

## Clipboard and displays

- **Clipboard.** Enable **Clipboard sync** in **Settings** on both computers before starting sharing. When the menus show **Clipboard Sync On**, copy plain text on either computer and paste it on the other. Sync starts with the next copy after connecting. It stops when sharing is paused or disconnected, skips content marked sensitive, and keeps no clipboard history. Allow pasteboard access if macOS asks.
- **Displays.** Open **Arrange Displays** from the connected Mac’s Bifrost menu. Drag Windows beside the selected Mac display and use **Edge alignment** to set the crossing segment. Save, then pause and resume Bifrost to apply the arrangement. [External display setup](docs/setup.md#use-an-external-display)

## Build from source

Install Go 1.27 or newer on both computers and Xcode Command Line Tools on the Mac.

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

## Setup and development

After building from source, run `.\bin\bifrost.exe app` on Windows or `./bin/bifrost app` on the Mac to open the setup window.

- [Start Bifrost at sign-in](docs/setup.md#start-bifrost-when-you-sign-in)
- [Troubleshoot LAN discovery](docs/setup.md#when-discovery-cant-find-windows) or [connect by IP](docs/setup.md#connect-by-ip-when-discovery-is-unavailable)
- [Run native input checks](docs/setup.md#troubleshoot-input-with-the-native-probes)
- [Test on two laptops](docs/testing.md) or [package a signed release](docs/release.md)

Run `go test ./...` and `go vet ./...`. CI builds and tests on macOS and Windows.

Bifrost is open source under the [MIT license](LICENSE).
