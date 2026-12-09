package fsx

import "time"

// Entry mirrors the API.md Entry object.
type Entry struct {
	Name       string    `json:"name"`
	Path       string    `json:"path"`
	Type       string    `json:"type"` // file | dir | symlink | other
	Size       int64     `json:"size"`
	Mtime      time.Time `json:"mtime"`
	Mode       string    `json:"mode"`
	ModeStr    string    `json:"mode_str"`
	UID        int       `json:"uid"`
	GID        int       `json:"gid"`
	Owner      string    `json:"owner"`
	Group      string    `json:"group"`
	Hidden     bool      `json:"hidden"`
	LinkTarget string    `json:"link_target"`
	LinkType   string    `json:"link_type"`
	Readable   bool      `json:"readable"`
	Writable   bool      `json:"writable"`

	ChildCount *int `json:"child_count,omitempty"`
}
