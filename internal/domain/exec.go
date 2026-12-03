// Package domain holds syswhy's core types and logic, free of I/O.
package domain

// ExecEvent is one process execution observed on the host.
type ExecEvent struct {
	PID  int    // in the kernel's initial PID namespace
	Comm string // command name, as truncated by the kernel
	Args string // argv joined by spaces, possibly truncated
}
