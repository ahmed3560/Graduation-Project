package httpx

import (
	"net/http"
	"slices"
	"strings"
)

var (
	corsAllowMethods  = strings.Join([]string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete, http.MethodOptions}, ", ")
	corsAllowHeaders  = "Authorization, Content-Type, Idempotency-Key, X-Org-Id"
	corsExposeHeaders = RequestIDHeader + ", Retry-After"
)

// corsMaxAge is how long, in seconds, a browser may cache a preflight answer.
const corsMaxAge = "600"

// CORS lets browsers on the given origins call the API. origins come from
// config.CORS.AllowedOrigins: exact origins such as http://localhost:5173, or "*"
// for every origin (refused in production by the config).
//
// A request from an allowed origin gets Access-Control-Allow-Origin set to that
// origin; any other origin gets no CORS headers, so the browser blocks it.
//
// A preflight (OPTIONS with Access-Control-Request-Method) is answered here with
// 204 and never reaches the router, which would otherwise send 405 for OPTIONS.
// Mount it right after RequestID.
func CORS(origins []string) func(http.Handler) http.Handler {
	allowAll := slices.Contains(origins, "*")
	allowed := make(map[string]bool, len(origins))
	for _, o := range origins {
		allowed[strings.ToLower(o)] = true
	}

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			// The answer depends on Origin, so caches must not share it across origins.
			h.Add("Vary", "Origin")

			origin := r.Header.Get("Origin")
			preflight := r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != ""
			ok := origin != "" && (allowAll || allowed[strings.ToLower(origin)])

			if preflight {
				h.Add("Vary", "Access-Control-Request-Method")
				h.Add("Vary", "Access-Control-Request-Headers")
				if ok {
					h.Set("Access-Control-Allow-Origin", origin)
					h.Set("Access-Control-Allow-Methods", corsAllowMethods)
					h.Set("Access-Control-Allow-Headers", corsAllowHeaders)
					h.Set("Access-Control-Max-Age", corsMaxAge)
				}
				w.WriteHeader(http.StatusNoContent)
				return
			}

			if ok {
				h.Set("Access-Control-Allow-Origin", origin)
				h.Set("Access-Control-Expose-Headers", corsExposeHeaders)
			}
			next.ServeHTTP(w, r)
		})
	}
}
