package proxy

import (
	"log/slog"
	"net/http"
	"net/http/httputil"
	"sync/atomic"
)

var _ http.Handler = (*Router)(nil)

type Router struct {
	mux atomic.Pointer[http.ServeMux]
}

func (r *Router) Update(backends []Backend) {
	newMux := http.NewServeMux()
	seen := make(map[string]bool)
	for _, b := range backends {
		if seen[b.Route] {
			slog.Warn("Skipping duplicated route", "route", b.Route, "backend", b.URL())
			continue
		} else {
			seen[b.Route] = true
		}
		target := b.URL()
		slog.Info("Updating route", "route", b.Route, "backend", target)
		rp := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
		}}

		h := http.StripPrefix(b.Route, rp)
		newMux.Handle(b.Route, h)
		newMux.Handle(b.Route+"/", h)
	}
	r.mux.Store(newMux)
}

func (r *Router) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	mux := r.mux.Load()
	if mux == nil {
		http.Error(w, "no routes loaded", http.StatusServiceUnavailable)
		return
	}
	mux.ServeHTTP(w, req)
}
