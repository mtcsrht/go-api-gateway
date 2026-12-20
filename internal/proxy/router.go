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
		rp := &httputil.ReverseProxy{Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			pr.SetXForwarded()
		}}
		newMux.Handle(b.Route+"/", rp)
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
