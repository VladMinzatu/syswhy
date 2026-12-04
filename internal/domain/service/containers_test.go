package service

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
	"github.com/VladMinzatu/syswhy/internal/domain/service/servicetest"
)

func added(id, name string) model.ContainerChange {
	return model.ContainerChange{Container: model.Container{ID: model.ContainerID(id), Name: name}}
}

func removed(id string) model.ContainerChange {
	return model.ContainerChange{Container: model.Container{ID: model.ContainerID(id)}, Removed: true}
}

func watch(t *testing.T, src *servicetest.ContainerSource) *ContainerList {
	t.Helper()
	svc, err := New(src)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	return svc.WatchContainers(ctx)
}

// awaitContainers calls Next until done holds, failing after a timeout.
func awaitContainers(t *testing.T, l *ContainerList, done func(ContainersSnapshot) bool) ContainersSnapshot {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var version uint64
	for {
		snap, err := l.Next(ctx, version)
		if err != nil {
			t.Fatalf("waiting for containers: %v (last: %+v)", err, l.Snapshot())
		}
		if done(snap) {
			return snap
		}
		version = snap.Version
	}
}

func names(cs []model.Container) []string {
	var out []string
	for _, c := range cs {
		out = append(out, c.Name)
	}
	return out
}

func TestContainerListAppliesChangesSortedByName(t *testing.T) {
	l := watch(t, &servicetest.ContainerSource{Changes: []model.ContainerChange{
		added("3", "web"), added("1", "db"), added("2", "cache"),
		removed("1"),
		removed("unknown"),
		added("3", "web"), // re-added: no duplicate
	}})
	snap := awaitContainers(t, l, func(s ContainersSnapshot) bool { return len(s.Containers) == 2 })
	if got := names(snap.Containers); len(got) != 2 || got[0] != "cache" || got[1] != "web" {
		t.Errorf("containers = %v, want [cache web]", got)
	}
	if snap.State != Running {
		t.Errorf("state = %v, want running", snap.State)
	}
}

func TestContainerListSameNameSortsByID(t *testing.T) {
	l := watch(t, &servicetest.ContainerSource{Changes: []model.ContainerChange{added("b", "x"), added("a", "x")}})
	snap := awaitContainers(t, l, func(s ContainersSnapshot) bool { return len(s.Containers) == 2 })
	if snap.Containers[0].ID != "a" {
		t.Errorf("containers = %+v, want a first", snap.Containers)
	}
}

func TestContainerListFailsWithSourceError(t *testing.T) {
	boom := errors.New("no docker socket")
	l := watch(t, &servicetest.ContainerSource{Changes: []model.ContainerChange{added("1", "db")}, Err: boom})
	snap := awaitContainers(t, l, func(s ContainersSnapshot) bool { return s.State != Running })
	if snap.State != Failed || !errors.Is(snap.Err, boom) {
		t.Errorf("got %v / %v, want failed / %v", snap.State, snap.Err, boom)
	}
	if len(snap.Containers) != 1 {
		t.Errorf("containers seen before failing should be kept, got %+v", snap.Containers)
	}
}

func TestContainerListStopsWithContext(t *testing.T) {
	svc, err := New(&servicetest.ContainerSource{})
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	l := svc.WatchContainers(ctx)
	cancel()
	snap := awaitContainers(t, l, func(s ContainersSnapshot) bool { return s.State != Running })
	if snap.State != Stopped || snap.Err != nil {
		t.Errorf("got %v / %v, want stopped / nil", snap.State, snap.Err)
	}
}
