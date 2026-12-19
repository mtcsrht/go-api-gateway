package docker

import (
	"context"

	"github.com/moby/moby/client"
)

type ContainerService interface {
	List(ctx context.Context, filter client.Filters) (*client.ContainerListResult, error)
}

type ContainerServiceImpl struct {
	*client.Client
}

func NewContainerService(client *client.Client) ContainerService {
	return &ContainerServiceImpl{client}
}

func (c *ContainerServiceImpl) List(ctx context.Context, filter client.Filters) (*client.ContainerListResult, error) {
	list, err := c.Client.ContainerList(ctx, client.ContainerListOptions{
		Filters: filter,
	})
	if err != nil {
		return nil, err
	}
	return &list, nil
}
