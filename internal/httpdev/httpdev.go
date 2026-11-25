// Package httpdev exposes the Wails asset server and runtime IPC over real
// HTTP so the UI can be exercised from a plain browser (development / CI
// only). Enabled by setting AWSTOOL_HTTP_ADDR, e.g. AWSTOOL_HTTP_ADDR=:9345.
//
// It implements the Wails AssetServerTransport contract: ServeAssets receives
// the internal asset handler (which serves the embedded frontend and proxies
// to the vite devserver in dev mode); runtime IPC is delegated to the stock
// HTTPTransport. ServeAssets is invoked by Wails after Start(), which is when
// the listener is launched.
package httpdev

import (
	"context"
	"net/http"
	"os"
	"sync/atomic"

	"github.com/wailsapp/wails/v3/pkg/application"
)

// Addr returns the configured listen address or "" when the HTTP dev server
// is disabled.
func Addr() string { return os.Getenv("AWSTOOL_HTTP_ADDR") }

// Transport serves assets and the /wails/runtime IPC endpoint over real HTTP.
type Transport struct {
	ipc     application.Transport // the stock HTTPTransport
	assets  atomic.Pointer[http.Handler]
	started bool
	addr    string
}

// NewTransport builds the dev transport for the given listen address.
func NewTransport(addr string) *Transport {
	return &Transport{
		ipc:  application.NewHTTPTransport(),
		addr: addr,
	}
}

// Start delegates to the stock HTTP IPC transport.
func (t *Transport) Start(ctx context.Context, p *application.MessageProcessor) error {
	return t.ipc.Start(ctx, p)
}

// Stop delegates to the stock HTTP IPC transport.
func (t *Transport) Stop() error { return t.ipc.Stop() }

// JSClient delegates to the stock HTTP IPC transport.
func (t *Transport) JSClient() []byte { return t.ipc.JSClient() }

// Handler delegates the HTTP middleware used by the webview asset chain.
func (t *Transport) Handler() func(http.Handler) http.Handler {
	if h, ok := t.ipc.(application.TransportHTTPHandler); ok {
		return h.Handler()
	}
	return nil
}

// ServeAssets stores the internal Wails asset handler and starts listening.
func (t *Transport) ServeAssets(h http.Handler) error {
	t.assets.Store(&h)
	if t.started {
		return nil
	}
	t.started = true
	inner := t.Handler()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/wails/runtime" && inner != nil {
			inner(http.NotFoundHandler()).ServeHTTP(w, r)
			return
		}
		if a := t.assets.Load(); a != nil {
			(*a).ServeHTTP(w, r)
			return
		}
		http.Error(w, "asset server not ready", http.StatusServiceUnavailable)
	})
	go func() {
		_ = http.ListenAndServe(t.addr, mux)
	}()
	return nil
}
