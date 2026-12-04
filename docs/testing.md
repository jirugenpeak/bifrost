# Bifrost test checklist

## Manual two-laptop checklist

- [ ] With fresh pairing files, start pairing on Windows first, then on the Mac. Compare the full code, decline on one side, and verify a connection cannot start. Try again and approve on both sides.
- [ ] With login startup enabled, sign out and back in on each laptop. Check that the Mac menu and Windows tray appear and that sharing works after confirming the Mac prompt.
- [ ] While holding a mouse button or modifier during a handoff, sleep Windows or unplug the selected display. Verify the Mac regains control and Windows can type and click normally after it wakes or reconnects.
- [ ] Change the Windows DHCP address on the same trusted network and wait for rediscovery. Approve the new connection and check that handoff works with the same saved pairing.

- [ ] Put Windows on the left. Start both commands without an IP, approve the macOS prompt, and cross at about 25%, 50%, and 75% of the Mac screen height. Check the entry height on Windows and the relative height on return.
- [ ] Click a harmless target on Windows once. Verify the Mac app gets no click. Try a right-click, vertical scroll, and a drag within Windows.
- [ ] Press Escape on the Mac while controlling Windows. Verify immediate Mac control and that Windows can click again.
- [ ] Connect again, hold a drag on Windows, and turn off Wi-Fi on either laptop. Verify that Mac control returns and the Windows receiver releases the held button after roughly one second. A release can drop the dragged item at its current position. Reconnect and verify no previous input repeats.
- [ ] With `controls` on both laptops, check the waiting, connected, and paused states. Pause on either side and verify input returns to the Mac. Resume, then sleep and wake Windows or change its Wi-Fi address to check rediscovery without typing an IP.
- [ ] Select an external display with a negative desktop origin on either laptop. Cross at three heights, click a harmless Windows target, and cross back. Check that the pointer can still cross a shared seam between two Mac displays locally.
- [ ] Use **Arrange Displays** to move Windows above the Mac and offset the two screens. Save, pause, and resume. Verify the pointer crosses and returns through the highlighted overlap.
- [ ] Repeat at Windows display scaling above 100%. Then try the other placements.
- [ ] With `--keyboard` enabled on both machines, type into Windows Notepad, then try Shift, both Ctrl keys, and the arrow keys. Verify the Mac foreground app receives the supported keys only while the pointer is local. Hold Shift and cut Wi-Fi, then type on the Windows keyboard to check that Shift was released.
- [ ] Enable clipboard sync on both laptops. Check that neither clipboard is replaced on connection. Copy and paste a short Unicode sample in each direction. Pause Bifrost and verify the next copy stays local.
