package wire

import "time"

// ActivityQuery is FilexNAS's read-only recent team activity extension.
// BeforeID is the last visible row returned on the preceding page.
type ActivityQuery struct {
	Search   string `json:"search,omitempty"`
	BeforeID int64  `json:"before_id,omitempty"`
	Limit    int    `json:"limit,omitempty"`
}

type ActivityItem struct {
	ID      int64     `json:"id"`
	Event   string    `json:"event"`
	Path    string    `json:"path"`
	Name    string    `json:"name"`
	Folder  string    `json:"folder"`
	ActorID int64     `json:"actor_id"`
	Actor   string    `json:"actor"`
	At      time.Time `json:"at"`
}

type ActivityPage struct {
	Items    []ActivityItem `json:"items"`
	BeforeID int64          `json:"before_id,omitempty"`
}
