package http

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestSessionListsAreEmptyNotNull(t *testing.T) {
	s, projects := newTestServer(t)
	const empty = `{"success":true,"data":[]}`

	assert.JSONEq(t, empty, send(s, "GET", "/api/sessions", localHost, nil, "").Body.String())
	assert.JSONEq(t, empty, send(s, "GET", "/api/sessions/running", localHost, nil, "").Body.String())

	project, err := projects.CreateProject("demo", "")
	require.NoError(t, err)

	for _, path := range []string{"/api/sessions", "/api/sessions/running", "/api/projects/" + project.ID + "/sessions"} {
		res := send(s, "GET", path, localHost, nil, "")
		assert.Equal(t, http.StatusOK, res.Code, path)
		assert.JSONEq(t, empty, res.Body.String(), path)
	}
}

func TestBackupAndRestoreOfNothingGiveEmptyLists(t *testing.T) {
	s, projects := newTestServer(t)
	project, err := projects.CreateProject("demo", "")
	require.NoError(t, err)

	json := http.Header{"Content-Type": {"application/json"}}
	path := "/api/projects/" + project.ID

	assert.Contains(t, send(s, "POST", path+"/backup", localHost, json, "").Body.String(), `"sessions":[]`)
	assert.Contains(t, send(s, "POST", path+"/restore", localHost, json, `{"sessions":[]}`).Body.String(), `"ids":[]`)
}
