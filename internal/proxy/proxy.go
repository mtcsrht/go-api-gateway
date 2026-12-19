package proxy

import (
	"net/http"
	"net/http/httputil"
)

func NewHandler(backends []Backend) http.Handler {
	mux := http.NewServeMux()
	for _, b := range backends {
		target := b.URL()
		rp := &httputil.ReverseProxy{Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(target)
			r.SetXForwarded()
		}}
		mux.Handle(b.Route+"/", rp)
	}
	return mux
}
