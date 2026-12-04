package model

import "time"

// Event is one data point from a tool: where it came from, plus a payload
// whose type depends on the tool (e.g. ExecData for "exec").
type Event struct {
	Tool   ToolID
	Origin Origin
	Data   any
}

// Origin says when and where an event happened.
type Origin struct {
	Time      time.Time
	Node      string       // empty in local mode
	Container *ContainerID // nil: not attributed to a container
	PID       int          // in the kernel's initial PID namespace
	Comm      string       // command name, as truncated by the kernel
}
