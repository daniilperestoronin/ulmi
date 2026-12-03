package list

import "time"

// SessionItem is the views projection of a persisted conversation for the
// sessions picker. App maps *session.Session into this type.
type SessionItem struct {
	ID           string
	Title        string
	Model        string
	Agent        string
	UpdatedAt    time.Time
	MessageCount int
}
