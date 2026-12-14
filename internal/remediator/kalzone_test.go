package remediator_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/adrianozp/kalzone/internal/remediator"
	"github.com/stretchr/testify/require"
)

type call struct {
	method, path, auth string
	body               map[string]any
}

func kalzoneServer(t *testing.T, status int, answer string) (remediator.Kalzone, *[]call) {
	t.Helper()
	var calls []call
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c := call{method: r.Method, path: r.URL.RequestURI(), auth: r.Header.Get("Authorization")}
		_ = json.NewDecoder(r.Body).Decode(&c.body)
		calls = append(calls, c)
		w.WriteHeader(status)
		_, _ = w.Write([]byte(answer))
	}))
	t.Cleanup(server.Close)
	return remediator.NewKalzone(server.URL+"/", "kz_remediator"), &calls
}

func Test_Kalzone_ReadsTheTokenIDFromWhoami(t *testing.T) {
	k, calls := kalzoneServer(t, http.StatusOK, `{"owner":{"login":"ana"},"token":{"id":"tok-1","name":"remediator"}}`)

	id, err := k.TokenID(context.Background())

	require.NoError(t, err)
	require.Equal(t, "tok-1", id)
	require.Equal(t, call{method: "GET", path: "/api/v1/whoami", auth: "Bearer kz_remediator"}, (*calls)[0])
}

func Test_Kalzone_RefusesASessionWithoutAToken(t *testing.T) {
	k, _ := kalzoneServer(t, http.StatusOK, `{"owner":{"login":"ana"}}`)

	_, err := k.TokenID(context.Background())

	require.ErrorContains(t, err, "no token")
}

func Test_Kalzone_ListsIncidentsWithTheQuery(t *testing.T) {
	k, calls := kalzoneServer(t, http.StatusOK, `{"items":[{"id":"i1","status":"investigating","token_id":"tok-1","started_at":"2026-12-14T10:00:00Z"}]}`)

	got, err := k.Incidents(context.Background(), url.Values{"status": {"investigating"}})

	require.NoError(t, err)
	require.Equal(t, "i1", got[0].ID)
	require.Equal(t, "tok-1", got[0].TokenID)
	require.Equal(t, "/api/v1/incidents?status=investigating", (*calls)[0].path)
}

func Test_Kalzone_OpensAndFinishesAnIncident(t *testing.T) {
	k, calls := kalzoneServer(t, http.StatusOK, `{"id":"i1","status":"failed"}`)
	alert := remediator.Alert{Name: strings.Repeat("a", 300), Service: "shop", Environment: "prod"}

	_, openErr := k.Open(context.Background(), alert)
	finished, finishErr := k.Finish(context.Background(), "i1", "failed", strings.Repeat("r", 20000))

	require.NoError(t, openErr)
	require.NoError(t, finishErr)
	require.Equal(t, "failed", finished.Status)
	require.Equal(t, "POST", (*calls)[0].method)
	require.Equal(t, "shop", (*calls)[0].body["service"])
	require.Len(t, (*calls)[0].body["alert"], 255)
	require.Equal(t, "PATCH", (*calls)[1].method)
	require.Equal(t, "/api/v1/incidents/i1", (*calls)[1].path)
	require.Len(t, (*calls)[1].body["report"], 16*1024)
	require.Equal(t, []any{}, (*calls)[1].body["actions"])
}

func Test_Kalzone_ReturnsTheRefusal(t *testing.T) {
	k, _ := kalzoneServer(t, http.StatusForbidden, `{"error":{"code":"err_missing_scope"}}`)

	_, err := k.Open(context.Background(), remediator.Alert{Name: "Down", Service: "shop", Environment: "prod"})

	require.ErrorContains(t, err, "403 Forbidden")
	require.ErrorContains(t, err, "err_missing_scope")
}
