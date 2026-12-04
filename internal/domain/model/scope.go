package model

import "errors"

// ContainerID is a container runtime's ID for a container.
type ContainerID string

// Scope is what a tool run targets: the whole host, or specific containers.
// It is declarative; backends translate it to their own filtering.
type Scope struct {
	Host       bool
	Containers []ContainerID
}

// HostScope targets everything on the host.
func HostScope() Scope { return Scope{Host: true} }

// Validate reports whether s targets exactly one of: the host, or a
// non-empty set of containers.
func (s Scope) Validate() error {
	switch {
	case s.Host && len(s.Containers) > 0:
		return errors.New("scope: host and containers are mutually exclusive")
	case !s.Host && len(s.Containers) == 0:
		return errors.New("scope: targets nothing")
	}
	for _, id := range s.Containers {
		if id == "" {
			return errors.New("scope: empty container ID")
		}
	}
	return nil
}
