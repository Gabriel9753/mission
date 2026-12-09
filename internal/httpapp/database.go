package httpapp

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"
)

const databasePath = "/datenbank/"

func (a *App) databaseTools(target *url.URL, publicHost string) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(req *httputil.ProxyRequest) {
			req.SetURL(target)
			// The SQL editor includes literal semicolons in the query string.
			req.Out.URL.RawQuery = req.In.URL.RawQuery
			req.Out.Host = publicHost
			if a.secure {
				req.Out.Header.Set("X-Forwarded-Proto", "https")
			}
			req.Out.Header.Del("Cookie")
			for _, cookie := range req.In.Cookies() {
				if cookie.Name != sessionCookie && cookie.Name != oidcCookie {
					req.Out.AddCookie(cookie)
				}
			}
		},
		ModifyResponse: func(response *http.Response) error {
			cookies := response.Cookies()
			response.Header.Del("Set-Cookie")
			for _, cookie := range cookies {
				cookie.Path = databasePath
				cookie.Domain = ""
				cookie.Secure = a.secure
				cookie.SameSite = http.SameSiteLaxMode
				response.Header.Add("Set-Cookie", cookie.String())
			}
			response.Header.Set("Cache-Control", "no-store")
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			http.Error(w, "Adminer ist gerade nicht erreichbar.", http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-store")
		if _, ok := a.requireAdmin(w, r); !ok {
			return
		}
		switch r.Method {
		case http.MethodPost:
			if origin := r.Header.Get("Origin"); (origin != "" && origin != a.origin) || r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				http.Error(w, "Die Anfrage stammt von einer anderen Website.", http.StatusForbidden)
				return
			}
		case http.MethodGet, http.MethodHead:
		default:
			w.Header().Set("Allow", "GET, HEAD, POST")
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		// Adminer supplies its own resource policy, including nonces for the query editor.
		w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
		_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(10 * time.Minute))
		proxy.ServeHTTP(w, r)
	})
}
