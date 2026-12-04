//go:build integration

package ig

import (
	"context"
	"fmt"
	"path/filepath"
	"testing"
	"time"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"

	runtimeclient "github.com/inspektor-gadget/inspektor-gadget/pkg/container-utils/runtime-client"
	"github.com/inspektor-gadget/inspektor-gadget/pkg/utils/host"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

const testImage = "docker.io/library/busybox:1.37"

// docker returns a client for the host's Docker daemon, with testImage
// pulled.
func docker(t *testing.T, ctx context.Context) *client.Client {
	t.Helper()
	socket := filepath.Join(host.HostRoot, runtimeclient.DockerDefaultSocketPath)
	cli, err := client.New(client.WithHost("unix://"+socket), client.WithAPIVersionNegotiation())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { cli.Close() })
	pull, err := cli.ImagePull(ctx, testImage, client.ImagePullOptions{})
	if err != nil {
		t.Fatalf("pulling %s: %v", testImage, err)
	}
	defer pull.Close()
	if err := pull.Wait(ctx); err != nil {
		t.Fatalf("pulling %s: %v", testImage, err)
	}
	return cli
}

// runContainer starts a container that sleeps, removed when the test ends.
func runContainer(t *testing.T, ctx context.Context, cli *client.Client, name string) model.ContainerID {
	t.Helper()
	created, err := cli.ContainerCreate(ctx, client.ContainerCreateOptions{
		Name:   name,
		Config: &container.Config{Image: testImage, Cmd: []string{"sleep", "300"}},
	})
	if err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	t.Cleanup(func() { removeContainer(cli, created.ID) })
	if _, err := cli.ContainerStart(ctx, created.ID, client.ContainerStartOptions{}); err != nil {
		t.Fatalf("starting %s: %v", name, err)
	}
	return model.ContainerID(created.ID)
}

func removeContainer(cli *client.Client, id string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	_, err := cli.ContainerRemove(ctx, id, client.ContainerRemoveOptions{Force: true})
	return err
}

// TestIntegrationContainers expects a container started before watching to
// be reported, then one started while watching to be added and removed.
func TestIntegrationContainers(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	cli := docker(t, ctx)
	prefix := fmt.Sprintf("syswhy-it-%d", time.Now().UnixNano())
	existing := runContainer(t, ctx, cli, prefix+"-existing")

	collections := NewCollections()
	defer collections.Close()
	src := NewContainers(collections)
	changes := make(chan model.ContainerChange, 64)
	done := make(chan error, 1)
	go func() {
		done <- src.Watch(ctx, func(c model.ContainerChange) { changes <- c })
	}()

	await := func(what string, match func(model.ContainerChange) bool) model.ContainerChange {
		t.Helper()
		for {
			select {
			case c := <-changes:
				if match(c) {
					t.Logf("%s: %+v", what, c)
					return c
				}
			case err := <-done:
				t.Fatalf("watch ended before %s: %v", what, err)
			case <-ctx.Done():
				t.Fatalf("timed out waiting for %s", what)
			}
		}
	}

	c := await("existing container listed", func(c model.ContainerChange) bool {
		return !c.Removed && c.Container.ID == existing
	})
	if c.Container.Name != prefix+"-existing" || c.Container.Image == "" || c.Container.Runtime != "docker" {
		t.Errorf("existing container not enriched: %+v", c.Container)
	}

	added := runContainer(t, ctx, cli, prefix+"-added")
	await("new container added", func(c model.ContainerChange) bool {
		return !c.Removed && c.Container.ID == added
	})
	if err := removeContainer(cli, string(added)); err != nil {
		t.Fatalf("removing: %v", err)
	}
	await("container removed", func(c model.ContainerChange) bool {
		return c.Removed && c.Container.ID == added
	})
}
