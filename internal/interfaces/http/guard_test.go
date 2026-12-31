package http

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/go-chi/chi/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/ajmasia/shellify/internal/application"
	"github.com/ajmasia/shellify/internal/infrastructure/storage"
)

const localHost = "localhost:3777"

func newTestServer(t *testing.T) (*Server, *application.ProjectService) {
	t.Helper()
	t.Setenv("SHELLIFY_CONFIG_DIR", t.TempDir())
	t.Setenv("TMPDIR", t.TempDir())

	store, err := storage.NewStorage()
	require.NoError(t, err)

	projectSvc := application.NewProjectService(store)
	launcherSvc, err := application.NewLauncherService(store, store, application.NewGeneratorService(store, store))
	require.NoError(t, err)

	return New(DefaultConfig(), projectSvc, application.NewSessionService(store, store), launcherSvc, store), projectSvc
}

func send(s *Server, method, path, host string, header http.Header, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Host = host
	for name, values := range header {
		req.Header[name] = values
	}

	res := httptest.NewRecorder()
	s.router.ServeHTTP(res, req)
	return res
}

func assertRefused(t *testing.T, res *httptest.ResponseRecorder, status int) {
	t.Helper()
	assert.Equal(t, status, res.Code)
	assert.Contains(t, res.Body.String(), `"success":false`)
	assert.Contains(t, res.Body.String(), `"error":"`)
}

func TestAPIRefusesForeignRequestsOnEveryRoute(t *testing.T) {
	s, _ := newTestServer(t)
	json := []string{"application/json"}
	routes := 0

	err := chi.Walk(s.router, func(method, route string, _ http.Handler, _ ...func(http.Handler) http.Handler) error {
		if !strings.HasPrefix(route, "/api") {
			return nil
		}
		routes++
		path := strings.NewReplacer("{projectId}", "x", "{sessionId}", "x").Replace(route)

		t.Run(method+" "+route, func(t *testing.T) {
			assertRefused(t, send(s, method, path, "evil.example:3777", http.Header{"Content-Type": json}, ""), http.StatusForbidden)
			assertRefused(t, send(s, method, path, localHost, http.Header{
				"Content-Type": json, "Origin": {"https://evil.example"},
			}, ""), http.StatusForbidden)
		})
		return nil
	})

	require.NoError(t, err)
	assert.NotZero(t, routes)
}

func TestAPIHost(t *testing.T) {
	s, _ := newTestServer(t)

	for _, host := range []string{"localhost", "localhost:3777", "LOCALHOST:9000", "127.0.0.1", "127.0.0.1:3777", "[::1]", "[::1]:3777"} {
		assert.Equal(t, http.StatusOK, send(s, "GET", "/api/health", host, nil, "").Code, host)
	}

	for _, host := range []string{"", "evil.example", "localhost.evil.example:3777", "127.0.0.1.evil.example", "evil.example:localhost", "192.168.1.10:3777", "0.0.0.0:3777"} {
		assertRefused(t, send(s, "GET", "/api/health", host, nil, ""), http.StatusForbidden)
	}
}

func TestAPIOrigin(t *testing.T) {
	s, _ := newTestServer(t)
	get := func(host string, origins ...string) *httptest.ResponseRecorder {
		return send(s, "GET", "/api/health", host, http.Header{"Origin": origins}, "")
	}

	assert.Equal(t, http.StatusOK, get(localHost, "http://localhost:3777").Code)
	assert.Equal(t, http.StatusOK, get("[::1]:3777", "http://[::1]:3777").Code)

	assertRefused(t, get(localHost, "http://localhost:5000"), http.StatusForbidden)
	assertRefused(t, get(localHost, "http://127.0.0.1:3777"), http.StatusForbidden)
	assertRefused(t, get(localHost, "https://localhost:3777"), http.StatusForbidden)
	assertRefused(t, get(localHost, "null"), http.StatusForbidden)
	assertRefused(t, get(localHost, ""), http.StatusForbidden)
	assertRefused(t, get(localHost, "http://localhost:3777", "https://evil.example"), http.StatusForbidden)
}

func TestAPIChangesNeedJSON(t *testing.T) {
	s, projects := newTestServer(t)
	body := `{"name":"demo"}`

	for _, contentType := range []string{"", "text/plain", "application/x-www-form-urlencoded", "multipart/form-data; boundary=x", "application/jsonp"} {
		header := http.Header{}
		if contentType != "" {
			header.Set("Content-Type", contentType)
		}
		for _, method := range []string{"POST", "PUT", "DELETE"} {
			assertRefused(t, send(s, method, "/api/projects", localHost, header, body), http.StatusUnsupportedMediaType)
		}
	}

	list, err := projects.ListProjects()
	require.NoError(t, err)
	assert.Empty(t, list)

	res := send(s, "POST", "/api/projects", localHost, http.Header{"Content-Type": {"application/json; charset=utf-8"}}, body)
	assert.Equal(t, http.StatusCreated, res.Code)
}

func TestValidateHost(t *testing.T) {
	for _, host := range []string{"localhost", "127.0.0.1", "::1"} {
		assert.NoError(t, ValidateHost(host), host)
	}

	for _, host := range []string{"", "0.0.0.0", "::", "192.168.1.10", "example.com"} {
		assert.ErrorContains(t, ValidateHost(host), "localhost, 127.0.0.1 or ::1", host)
	}
}

func TestServerAddrWithIPv6(t *testing.T) {
	s := &Server{config: Config{Host: "::1", Port: 3777}}
	assert.Equal(t, "[::1]:3777", s.Addr())
}
