package prompthistory

import "strings"

// Navigator provides readline-style ↑/↓ recall over an in-memory entry list
// (newest-first) with a draft buffer for the unsubmitted composer text.
type Navigator struct {
	entries []string // newest first
	index   int      // -1 = not browsing
	draft   string
}

// NewNavigator returns an empty navigator.
func NewNavigator() *Navigator {
	return &Navigator{index: -1}
}

// SetEntries replaces the recall list (newest-first) and exits browsing.
func (n *Navigator) SetEntries(entries []string) {
	n.entries = append([]string(nil), entries...)
	n.index = -1
	n.draft = ""
}

// Entries returns a copy of the newest-first list.
func (n *Navigator) Entries() []string {
	return append([]string(nil), n.entries...)
}

// Browsing reports whether the navigator is currently recalling history.
func (n *Navigator) Browsing() bool { return n.index >= 0 }

// CanUp reports whether there is at least one history entry.
func (n *Navigator) CanUp() bool { return len(n.entries) > 0 }

// Up moves to an older entry. On the first Up, current is saved as the draft.
// ok is false when there is no history.
func (n *Navigator) Up(current string) (text string, ok bool) {
	if len(n.entries) == 0 {
		return "", false
	}
	if n.index < 0 {
		n.draft = current
		n.index = 0
		return n.entries[0], true
	}
	if n.index+1 < len(n.entries) {
		n.index++
	}
	return n.entries[n.index], true
}

// Down moves toward newer entries. Past the newest entry, the draft is
// restored and browsing ends. ok is false when not browsing.
func (n *Navigator) Down() (text string, ok bool) {
	if n.index < 0 {
		return "", false
	}
	if n.index == 0 {
		n.index = -1
		draft := n.draft
		n.draft = ""
		return draft, true
	}
	n.index--
	return n.entries[n.index], true
}

// Accept clears browsing state without changing the entry list (user edited
// or submitted the recalled text).
func (n *Navigator) Accept() {
	n.index = -1
	n.draft = ""
}

// Reset clears browsing state (same as Accept).
func (n *Navigator) Reset() { n.Accept() }

// Push prepends text as the newest entry. Empty text and consecutive
// duplicates are ignored. Browsing state is cleared.
func (n *Navigator) Push(text string) {
	text = strings.TrimSpace(text)
	if text == "" {
		return
	}
	if len(n.entries) > 0 && n.entries[0] == text {
		n.Accept()
		return
	}
	n.entries = append([]string{text}, n.entries...)
	n.Accept()
}

// Search returns newest-first matches for query (case-insensitive substring),
// collapsing exact-text duplicates to the newest occurrence.
// An empty query returns all entries with the same dedupe.
func Search(entries []string, query string) []string {
	q := strings.ToLower(strings.TrimSpace(query))
	seen := make(map[string]struct{}, len(entries))
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if q != "" && !strings.Contains(strings.ToLower(e), q) {
			continue
		}
		if _, ok := seen[e]; ok {
			continue
		}
		seen[e] = struct{}{}
		out = append(out, e)
	}
	return out
}
