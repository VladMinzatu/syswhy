package model

import "time"

// Container is a container on the node.
type Container struct {
	ID        ContainerID
	Name      string
	Image     string
	Runtime   string // e.g. "docker"
	PID       int    // its first process, in the kernel's initial PID namespace
	StartedAt time.Time
}

// ContainerChange is a container appearing, or going away if Removed.
type ContainerChange struct {
	Container Container
	Removed   bool
}

// Short returns the ID abbreviated to 12 characters, as container runtimes
// display it.
func (id ContainerID) Short() string {
	if len(id) > 12 {
		return string(id[:12])
	}
	return string(id)
}
