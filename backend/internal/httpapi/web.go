package httpapi

import (
	"mime"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"

	"pehli-saans/backend/internal/fault"
)

// contentSecurity is the policy for the web app. Only the app's own origin
// may run scripts or be contacted (WebSocket included); styles allow inline
// attributes for animation; the microphone is the only device it may use.
const contentSecurity = "default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; " +
	"img-src 'self' data: blob:; font-src 'self' data:; media-src 'self' blob: data:; connect-src 'self' ws: wss:; " +
	"worker-src 'self' blob:; manifest-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'; object-src 'none'"

// The system MIME table varies by platform (Windows lacks these), so the
// types the web app relies on are registered explicitly.
func init() {
	for ext, kind := range map[string]string{".webmanifest": "application/manifest+json", ".woff2": "font/woff2",
		".js": "text/javascript; charset=utf-8", ".svg": "image/svg+xml"} {
		_ = mime.AddExtensionType(ext, kind)
	}
}

// webApp serves the built single-page app from dir: real files when they
// exist, index.html for client-side routes. Fingerprinted assets are cached
// for a year; everything else is revalidated so a deploy shows at once.
func webApp(dir string) http.HandlerFunc {
	root := http.Dir(dir)
	files := http.FileServer(root)
	return func(w http.ResponseWriter, r *http.Request) {
		clean := path.Clean("/" + r.URL.Path)
		info, err := os.Stat(filepath.Join(dir, filepath.FromSlash(clean)))
		if err != nil || info.IsDir() {
			if path.Ext(clean) != "" && clean != "/" {
				http.NotFound(w, r) // a missing asset, not a route
				return
			}
			clean = "/index.html"
		}
		h := w.Header()
		switch {
		case strings.HasPrefix(clean, "/assets/"):
			h.Set("Cache-Control", "public, max-age=31536000, immutable")
		case clean == "/sw.js":
			h.Set("Cache-Control", "no-cache")
			h.Set("Service-Worker-Allowed", "/")
		default:
			h.Set("Cache-Control", "no-cache")
		}
		if clean == "/index.html" {
			h.Set("Content-Security-Policy", contentSecurity)
			h.Set("Referrer-Policy", "same-origin")
			h.Set("Permissions-Policy", "microphone=(self), camera=(), geolocation=(), payment=()")
			h.Set("X-Frame-Options", "DENY")
			r.URL.Path = "/"
			http.ServeFile(w, r, filepath.Join(dir, "index.html"))
			return
		}
		r.URL.Path = clean
		files.ServeHTTP(w, r)
	}
}

// fallback serves the web app for page navigations and a JSON 404 for
// everything else, so API clients never receive HTML.
func (a *api) fallback(web http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		api := strings.HasPrefix(r.URL.Path, "/api/") || strings.HasPrefix(r.URL.Path, "/webhooks/")
		if web != nil && !api && (r.Method == http.MethodGet || r.Method == http.MethodHead) {
			web(w, r)
			return
		}
		a.respondError(w, fault.New(404, "NOT_FOUND", "Route not found."))
	}
}

// sameOrigin reports whether a browser Origin names this server itself: the
// web app it serves. Such requests are not cross-origin, so they need no
// configured PEHLI_ORIGIN. The loopback-host and bearer-token checks still
// apply, which is what stops DNS-rebinding pages from using them.
func sameOrigin(origin, host string) bool {
	u, err := url.Parse(origin)
	return err == nil && u.Host != "" && strings.EqualFold(u.Host, host)
}
