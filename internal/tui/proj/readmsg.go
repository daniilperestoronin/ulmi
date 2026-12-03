package proj

import (
	"encoding/json"
	"fmt"
)

// FormatReadMessages builds chat lines for a read-tool result.
func FormatReadMessages(prefix, output, rawArgs string) []string {
	files := SplitMultiFileOutput(output)
	if len(files) <= 1 {
		subject := ExtractSubject("read", json.RawMessage(rawArgs))
		if subject != "" {
			return []string{fmt.Sprintf("%s read: %s\n%s", prefix, subject, output)}
		}
		return []string{fmt.Sprintf("%s read:\n%s", prefix, output)}
	}
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, fmt.Sprintf("%s read: %s\n%s", prefix, f.Path, f.Content))
	}
	return out
}
