package model

import "testing"

func TestScopeValidate(t *testing.T) {
	tests := []struct {
		name  string
		scope Scope
		ok    bool
	}{
		{"host", HostScope(), true},
		{"containers", Scope{Containers: []ContainerID{"a", "b"}}, true},
		{"nothing", Scope{}, false},
		{"host and containers", Scope{Host: true, Containers: []ContainerID{"a"}}, false},
		{"empty container ID", Scope{Containers: []ContainerID{""}}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.scope.Validate(); (err == nil) != tt.ok {
				t.Errorf("Validate() = %v, want ok=%v", err, tt.ok)
			}
		})
	}
}
