# Bifrost setup guide

See the [README](../README.md) for an overview and build commands. Run the commands below from the Bifrost checkout on each machine.

## Compatibility

- **Mac source** — Apple Silicon with Core Graphics input permissions. The project builds and tests on macOS 15 in CI.
- **Windows receiver** — x64 Windows 11, or Windows 10 version 1703 and later with Per-Monitor V2 support. Use a signed-in interactive desktop and test input in regular apps at the receiver’s integrity level.
- **Network** — A local network that allows both computers to communicate. Direct connection can bypass blocked multicast discovery when the laptop addresses are still reachable.
- **Displays** — One selected screen on each computer. Mac display changes stop sharing so you can resume with the current arrangement.
- **Keyboard** — The Windows layout determines characters. Bifrost forwards supported key positions. Caps Lock, Fn, media keys, and ISO/JIS-specific key positions stay local.

## Permissions

- **macOS.** In **System Settings → Privacy & Security → Device Control and Data Access** (**Accessibility** on earlier macOS versions), grant access to the source executable or the Terminal app if macOS attributes the permission request to Terminal. Quit and reopen Terminal after changing its permission. Check **Input Monitoring** if the event tap fails or Escape never reaches the probe. Keep the executable at a stable path while testing.
- **Windows.** Run the receiver in your signed-in desktop session. Use a trusted Wi-Fi network that permits traffic between clients. Use the [one-time firewall setup](#windows-firewall-setup) to allow the receiver on trusted Private networks.

Windows input injection is limited to apps at the receiver’s integrity level or lower. Test with a regular app such as Notepad. Administrator prompts, the lock screen, and simultaneous use of the Windows mouse are outside this prototype’s scope. [Windows input restrictions](https://learn.microsoft.com/en-us/windows/win32/api/winuser/nf-winuser-sendinput)

## Windows firewall setup

In the Windows app, choose **Settings → Set Up Windows Firewall** and approve the administrator prompt. For a command-line setup, open PowerShell **as Administrator** in the Bifrost folder and run:

```powershell
.\scripts\install-windows-firewall.ps1 -Discovery
```

Approve the rules when prompted. The installer allows inbound TCP 47474 for the packaged `Bifrost.exe` or the source-built `bin\bifrost.exe` from the local subnet on **Private** networks. `-Discovery` adds UDP 5353 with the same scope for automatic discovery. Omit it for direct connections. Add `-WhatIf` to preview the rules.

The rules still apply when the Mac gets a new IP on the same subnet. Bifrost authenticates the paired Mac by certificate. If you move the executable, rerun the script from its new folder. To remove the rules managed by the script, run:

```powershell
Remove-NetFirewallRule -Name 'Bifrost-TCP-47474-Private-LAN'
Remove-NetFirewallRule -Name 'Bifrost-mDNS-Private-LAN' # If installed
```

## Pair the two computers

1. Start `bifrost controls` on both computers on the same network. The controls stay available while waiting for your first pairing.
2. Choose **Pair a Computer** in the Windows tray, then choose **Pair a Computer** in the Mac menu bar.
3. Compare the entire code shown by Bifrost on both screens. Approve only if all four groups match. Both computers must approve for Bifrost to save the peer certificate.
4. Choose **Resume** on Windows and then on the Mac. Accept the Mac’s input-sharing prompt when it appears.

If discovery is blocked, keep the Windows pairing attempt open and run `./bin/bifrost pair --connect WINDOWS_IP:47474` on the Mac with the real Windows Wi-Fi address. Compare the full code before approving.

### Pair manually as a fallback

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

## When discovery can’t find Windows

Join the same network on both machines. The Windows receiver advertises its current address with mDNS. It prefers the adapter named **Wi-Fi** when several are available. If your adapter uses a different name, pass it explicitly with `controls --interface "Wi-Fi 2"` on Windows. Some networks block multicast or isolate clients. Switch to a network that allows devices to reach one another, or use the direct connection below when only multicast is blocked.

## Connect by IP when discovery is unavailable

Some hotspots or networks block multicast discovery. Find the Windows **Wi-Fi IPv4 Address** with `ipconfig` and use the direct connection. Start the receiver first in PowerShell.

```powershell
ipconfig
$WindowsIP = Read-Host "Windows Wi-Fi IPv4 address"
.\bin\bifrost.exe controls --listen "${WindowsIP}:47474" --no-discovery
```

Then start the source in macOS Terminal using the same Windows IPv4 address.

```sh
printf 'Windows Wi-Fi IPv4 address: '
read -r WINDOWS_IP
./bin/bifrost controls --connect "$WINDOWS_IP:47474"
```

`--side` accepts `left`, `right`, `above`, or `below`, relative to the Mac. The cursor crosses after reaching that edge and continuing outward with all buttons up. Escape while on Windows stops the Mac source immediately. Choose **Resume** on the Mac to share again. Ctrl+C in either Bifrost terminal ends that process.

## Use an external display

Bifrost connects one selected display on the Mac to one selected display on Windows. Both use their primary display by default. After connecting with the desktop controls, open **Arrange Displays** from the Mac menu bar. Choose a Mac display, drag the Windows screen around it, and use **Edge alignment** to adjust the orange crossing segment. Save the layout, then pause and resume sharing to apply it. To use a Windows external display, choose it on Windows with the commands below before connecting.

Run `displays` on each laptop to see the IDs, sizes, and desktop origins. Use the ID printed on each laptop locally.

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

Quit existing Bifrost sessions before starting these commands. On the Mac, explicit `--display` or `--side` options override the saved layout for that launch. `--display` also works with `source` and `receive`. `--side` places the selected Windows display relative to the selected Mac display. Use an exposed edge of the Mac display. Parts of an edge that lead to another Mac display keep their normal local behavior. Bifrost maps the crossing to the same relative position on the Windows edge even when the displays have different sizes. If you unplug or rearrange a display, check `displays` and resume or restart with the appropriate ID.

## Start Bifrost when you sign in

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

## Troubleshoot input with the native probes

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
