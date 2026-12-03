package sess

import "strings"

// TitleFromText derives a short session title from the first user message.
func TitleFromText(text string) string {
	s := strings.TrimSpace(text)
	if strings.HasPrefix(s, "/") {
		return ""
	}
	if idx := strings.IndexByte(s, '\n'); idx >= 0 {
		s = s[:idx]
	}
	s = strings.TrimSpace(s)
	runes := []rune(s)
	if len(runes) > 60 {
		s = string(runes[:57]) + "…"
	}
	return s
}

// CustomSlashDisplay is the chat line for a user-defined slash command.
func CustomSlashDisplay(name, args, display string) string {
	if display != "" {
		return display
	}
	if args != "" {
		return "/" + name + " " + args
	}
	return "/" + name
}
