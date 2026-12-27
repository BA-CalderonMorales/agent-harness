// Package mobileweb holds the static web client served by the local
// agent-harness server and shown inside the Android WebView. It embeds
// plain HTML, CSS, and JavaScript so the app works offline with no CDN.
package mobileweb

import (
	"embed"
	"io/fs"
	"net/http"
)

//go:embed static
var assets embed.FS

// Handler serves the embedded static client.
func Handler() http.Handler {
	sub, err := fs.Sub(assets, "static")
	if err != nil {
		return http.NotFoundHandler()
	}
	return http.FileServer(http.FS(sub))
}

// Index returns the index page bytes, used by tests and hosts that need
// to verify the embedded client is present.
func Index() ([]byte, error) {
	return assets.ReadFile("static/index.html")
}
