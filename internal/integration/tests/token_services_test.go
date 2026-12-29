package tests

import (
	"net/http"
	"testing"

	"github.com/adrianozp/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

func reviewsOnly(t *testing.T, s *integration.Suite, p people, scopes ...string) *integration.Client {
	t.Helper()
	p.root.MustJSON(t, http.MethodPost, "/api/v1/services", reviewsService(), http.StatusCreated, nil)
	body := map[string]any{"name": "healer", "scopes": scopes, "bypass": true, "services": []string{"reviews-api"}}
	return agentFor(t, s, p.root, body)
}

func Test_AnAdminsTokenThatNamesAServiceReadsOnlyIt(t *testing.T) {
	s, p := setupPlaces(t)
	agent := reviewsOnly(t, s, p, "read")
	var list serviceList
	var events auditEvents

	agent.MustJSON(t, http.MethodGet, "/api/v1/services", nil, http.StatusOK, &list)
	agent.MustJSON(t, http.MethodGet, "/api/v1/audit", nil, http.StatusOK, &events)
	hidden := agent.Do(t, http.MethodGet, "/api/v1/config/places-api/prod", nil)

	require.Len(t, list.Services, 1)
	require.Equal(t, "reviews-api", list.Services[0].Slug)
	require.True(t, hasTarget(events, "reviews-api"))
	require.False(t, hasTarget(events, "places-api"))
	require.Equal(t, http.StatusNotFound, hidden.Status, hidden.Body)
}

func Test_AnAdminsTokenThatNamesAServiceChangesOnlyIt(t *testing.T) {
	s, p := setupPlaces(t)
	releaseID := builtRelease(t, s, p)
	deploymentID := deployedToProd(t, s, p, releaseID)
	agent := reviewsOnly(t, s, p, "read", "remediate", "deploy", "config", "services", "protected")
	change := map[string]any{"set_env": map[string]string{"A": "1"}}

	own := agent.Do(t, http.MethodPost, "/api/v1/config/reviews-api/prod/revisions", change)
	require.Equal(t, http.StatusCreated, own.Status, own.Body)
	for _, r := range []struct {
		path string
		body any
	}{
		{"/api/v1/runtime/places-api/prod/restart", nil},
		{"/api/v1/runtime/places-api/prod/resize", map[string]int{"cpu_millis": 500}},
		{"/api/v1/deployments/" + deploymentID + "/rollback", nil},
		{"/api/v1/config/places-api/prod/revisions", change},
		{"/api/v1/incidents", map[string]string{"service": "places-api", "environment": "prod", "alert": "x"}},
		{"/api/v1/services", map[string]string{"slug": "third-api", "name": "Third", "image_repository": "docker.io/adrianozdp/third-api"}},
	} {
		answer := agent.Do(t, http.MethodPost, r.path, r.body)
		require.Contains(t, []int{http.StatusNotFound, http.StatusForbidden}, answer.Status, r.path+" "+answer.Body)
	}
}

func Test_TheTokensPageNamesServices(t *testing.T) {
	_, p := setupPlaces(t)
	form := tokenForm(p.root.CSRFToken, "healer")
	form.Set("services", "places-api")

	created := p.root.Form(t, "/tokens", form)

	require.Equal(t, http.StatusOK, created.Status, created.Body)
	require.Contains(t, created.Body, `name="services" value="places-api"`)
	require.Contains(t, created.Body, " · places-api</div>")
}
