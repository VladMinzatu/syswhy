package model

import "testing"

func TestContainerIDShort(t *testing.T) {
	for id, want := range map[ContainerID]string{
		"0123456789abcdef": "0123456789ab",
		"0123456789ab":     "0123456789ab",
		"abc":              "abc",
	} {
		if got := id.Short(); got != want {
			t.Errorf("%q.Short() = %q, want %q", id, got, want)
		}
	}
}
