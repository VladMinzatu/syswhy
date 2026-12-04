package servicetest

import (
	"context"

	"github.com/VladMinzatu/syswhy/internal/domain/model"
)

// ContainerSource is a fake service.ContainerSource. Watch reports Changes,
// then returns Err if set; otherwise it waits for ctx and returns ctx.Err(),
// like a real source.
type ContainerSource struct {
	Changes []model.ContainerChange
	Err     error
}

func (s *ContainerSource) Watch(ctx context.Context, fn func(model.ContainerChange)) error {
	for _, c := range s.Changes {
		fn(c)
	}
	if s.Err != nil {
		return s.Err
	}
	<-ctx.Done()
	return ctx.Err()
}
