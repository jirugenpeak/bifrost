package handoff

const (
	leftWindowsScan  = 0xe05b
	rightWindowsScan = 0xe05c
	leftControlScan  = 0x1d
)

type commandKey struct {
	scan uint16
	sent bool
	used bool
}

type macShortcuts struct {
	commands  [2]commandKey
	swallowed map[uint16]bool
}

func newMacShortcuts() *macShortcuts {
	return &macShortcuts{
		commands:  [2]commandKey{{scan: leftWindowsScan}, {scan: rightWindowsScan}},
		swallowed: make(map[uint16]bool),
	}
}

func (m *macShortcuts) forward(s *Source, scan uint16, down bool) bool {
	for i := range m.commands {
		command := &m.commands[i]
		if scan != command.scan {
			continue
		}
		if down {
			return true
		}
		sent, used := command.sent, command.used
		command.sent, command.used = false, false
		switch {
		case sent:
			return s.sendKey(scan, false)
		case used:
			return true
		default:
			// A standalone Command tap should still open Start.
			return s.sendKey(scan, true) && s.sendKey(scan, false)
		}
	}

	if m.swallowed[scan] {
		if !down {
			delete(m.swallowed, scan)
		}
		return true
	}

	// Scan codes for A, C, V, X and L on the Windows side.
	if down && (scan == 0x1e || scan == 0x2e || scan == 0x2f || scan == 0x2d || scan == 0x26) && m.onlyCommandHeld(s) {
		for i := range m.commands {
			command := &m.commands[i]
			if _, held := s.keys[command.scan]; held {
				command.used = true
			}
		}
		m.swallowed[scan] = true
		return s.sendKey(leftControlScan, true) &&
			s.sendKey(scan, true) && s.sendKey(scan, false) &&
			s.sendKey(leftControlScan, false)
	}

	return (!down || m.flushCommands(s)) && s.sendKey(scan, down)
}

func (m *macShortcuts) onlyCommandHeld(s *Source) bool {
	count := 0
	for _, command := range m.commands {
		if _, held := s.keys[command.scan]; held {
			if command.sent {
				return false
			}
			count++
		}
	}
	// Source.Key has already recorded the letter that just went down.
	return count > 0 && len(s.keys) == count+1
}

func (m *macShortcuts) flushCommands(s *Source) bool {
	for i := range m.commands {
		command := &m.commands[i]
		if _, held := s.keys[command.scan]; held && !command.sent {
			if !s.sendKey(command.scan, true) {
				return false
			}
			command.sent = true
		}
	}
	return true
}
