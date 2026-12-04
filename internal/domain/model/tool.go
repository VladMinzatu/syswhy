package model

// ToolID identifies a tool across backends, e.g. "exec".
type ToolID string

// Tool is something syswhy can run on a Scope, producing Events.
type Tool struct {
	ID      ToolID
	Title   string // short, for lists
	Help    string // one sentence: what it shows
	Backend string // e.g. "ig"; for display, never branched on
}
