package discovery

import (
	"context"
	"go-api-gateway/internal/config"
	"go-api-gateway/internal/docker"
	"go-api-gateway/internal/proxy"
	"log/slog"
	"net/netip"
	"strconv"

	"github.com/moby/moby/api/types/container"
	"github.com/moby/moby/client"
)

func containerIP(c container.Summary) (netip.Addr, bool) {
	if c.NetworkSettings == nil {
		return netip.Addr{}, false
	}
	for _, n := range c.NetworkSettings.Networks {
		if n.IPAddress.IsValid() {
			return n.IPAddress, true
		}
	}
	return netip.Addr{}, false
}

func Backends(ctx context.Context, c docker.ContainerService, labels config.Labels) ([]proxy.Backend, error) {
	filter := make(client.Filters)
	filter.Add("label", labels.Enable+"=true")
	res, err := c.List(ctx, filter)
	if err != nil {
		return nil, err
	}

	var backends []proxy.Backend
	for _, v := range res.Items {
		route := v.Labels[labels.Route]
		port, err := strconv.Atoi(v.Labels[labels.Port])
		if route == "" || err != nil {
			slog.Warn("skipping container due to invalid labels", "id", v.ID)
			continue
		}
		ip, ok := containerIP(v)
		if !ok {
			slog.Warn("skipping container due to invalid network settings", "id", v.ID)
			continue
		}
		backends = append(backends, proxy.Backend{Addr: ip, Port: port, Route: route})
	}
	if len(backends) == 0 {
		slog.Warn("no containers found having the reverse-proxy enabled")
	}
	return backends, nil
}
