package proxy

import (
	"net"
	"net/netip"
	"net/url"
	"strconv"
)

type Backend struct {
	Addr  netip.Addr
	Port  int
	Route string
}

func (b *Backend) URL() *url.URL {
	return &url.URL{
		Scheme: "http",
		Host:   net.JoinHostPort(b.Addr.String(), strconv.Itoa(b.Port)),
	}
}
