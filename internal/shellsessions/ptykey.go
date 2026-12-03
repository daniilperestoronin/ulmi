package shellsessions

// EncodePtyKey maps a Bubble Tea key name to bytes for a PTY slave.
// Returns nil when the key should be ignored.
func EncodePtyKey(key string) []byte {
	switch key {
	case "ctrl+c":
		return []byte{0x03}
	case "ctrl+d":
		return []byte{0x04}
	case "ctrl+z":
		return []byte{0x1a}
	case "enter":
		return []byte{'\n'}
	case "tab":
		return []byte{'\t'}
	case "backspace":
		return []byte{0x7f}
	case "up":
		return []byte{0x1b, '[', 'A'}
	case "down":
		return []byte{0x1b, '[', 'B'}
	case "right":
		return []byte{0x1b, '[', 'C'}
	case "left":
		return []byte{0x1b, '[', 'D'}
	default:
		if len(key) == 1 {
			return []byte(key)
		}
		return nil
	}
}
