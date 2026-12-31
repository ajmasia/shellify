package http

import (
	"fmt"
	"mime"
	"net"
	"net/http"
	"slices"
	"strings"

	"github.com/ajmasia/shellify/internal/interfaces/http/handlers"
)

// localHosts are the only names the server listens on and answers to.
var localHosts = []string{"localhost", "127.0.0.1", "::1"}

// ValidateHost returns an error unless host is one of this machine's own names:
// the API has no authentication, so it must not be reachable from the network.
func ValidateHost(host string) error {
	if !slices.Contains(localHosts, host) {
		return fmt.Errorf("invalid host %q: the server only listens on this machine, use localhost, 127.0.0.1 or ::1", host)
	}
	return nil
}

// localOnly refuses the requests a web page of another site could send to the API.
// The Host check stops DNS rebinding, the Origin check other pages, and the JSON
// content type the requests a browser sends without asking the server first.
func localOnly(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case !isLocalHost(r.Host):
			handlers.Error(w, http.StatusForbidden, "host not allowed")
		case !isOwnOrigin(r):
			handlers.Error(w, http.StatusForbidden, "origin not allowed")
		case changesState(r.Method) && !isJSON(r):
			handlers.Error(w, http.StatusUnsupportedMediaType, "content type must be application/json")
		default:
			next.ServeHTTP(w, r)
		}
	})
}

// isLocalHost reports whether a Host header, with or without a port, names this machine.
func isLocalHost(host string) bool {
	name, _, err := net.SplitHostPort(host)
	if err != nil {
		name = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	return slices.Contains(localHosts, strings.ToLower(name))
}

// isOwnOrigin reports whether the request comes from the page this server serves.
// Tools outside a browser send no Origin at all.
func isOwnOrigin(r *http.Request) bool {
	origins := r.Header.Values("Origin")
	if len(origins) == 0 {
		return true
	}
	return len(origins) == 1 && strings.EqualFold(origins[0], "http://"+r.Host)
}

func changesState(method string) bool {
	return method != http.MethodGet && method != http.MethodHead && method != http.MethodOptions
}

func isJSON(r *http.Request) bool {
	mediaType, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	return err == nil && mediaType == "application/json"
}
