package tests

import (
	"net/http"
	"strings"
	"testing"

	"github.com/klzn-labs/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

const secretValue = "s3cr3t-hunter2-value"

type people struct {
	root, mia, bob, eve *integration.Client
}

func setupPlaces(t *testing.T, tweaks ...integration.Option) (*integration.Suite, people) {
	t.Helper()
	suite := integration.NewSuite(t, tweaks...)
	p := people{root: suite.SignIn(t, "root"), mia: suite.SignIn(t, "mia"), bob: suite.SignIn(t, "bob"), eve: suite.SignIn(t, "eve")}
	placesService(t, p, map[string]string{"slug": "places-api", "name": "Places API", "image_repository": "docker.io/adrianozdp/places-api"})
	return suite, p
}

func placesService(t *testing.T, p people, body map[string]string) {
	t.Helper()
	p.mia.MustJSON(t, http.MethodPost, "/api/v1/services", body, http.StatusCreated, nil)
	grant(t, p.mia, body["slug"], "bob", "dev")
}

func grant(t *testing.T, c *integration.Client, service, login, role string) {
	t.Helper()
	c.MustJSON(t, http.MethodPut, "/api/v1/services/"+service+"/members/"+login, map[string]string{"role": role}, http.StatusOK, nil)
}

func Test_DevsEditDevButOnlyMaintainersEditProd(t *testing.T) {
	_, p := setupPlaces(t)
	change := map[string]any{"set_env": map[string]string{"LOG_LEVEL": "debug"}}

	bobDev := p.bob.Do(t, http.MethodPost, "/api/v1/config/places-api/dev/revisions", change)
	bobProd := p.bob.Do(t, http.MethodPost, "/api/v1/config/places-api/prod/revisions", change)
	miaProd := p.mia.Do(t, http.MethodPost, "/api/v1/config/places-api/prod/revisions", change)
	eveDev := p.eve.Do(t, http.MethodPost, "/api/v1/config/places-api/dev/revisions", change)

	require.Equal(t, http.StatusCreated, bobDev.Status, bobDev.Body)
	require.Equal(t, http.StatusForbidden, bobProd.Status, bobProd.Body)
	require.Equal(t, http.StatusCreated, miaProd.Status, miaProd.Body)
	require.Equal(t, http.StatusForbidden, eveDev.Status, eveDev.Body)
}

func Test_RevisionsAreNumberedAndHistoryKeepsOldValues(t *testing.T) {
	_, p := setupPlaces(t)
	path := "/api/v1/config/places-api/dev/revisions"
	p.bob.MustJSON(t, http.MethodPost, path, map[string]any{"set_env": map[string]string{"A": "1"}}, http.StatusCreated, nil)
	p.bob.MustJSON(t, http.MethodPost, path, map[string]any{"set_env": map[string]string{"A": "2"}, "message": "bump"}, http.StatusCreated, nil)
	var history struct {
		Revisions []struct {
			Number  int               `json:"number"`
			Env     map[string]string `json:"env"`
			Message string            `json:"message"`
		} `json:"items"`
	}

	p.bob.MustJSON(t, http.MethodGet, path, nil, http.StatusOK, &history)

	require.Len(t, history.Revisions, 2)
	require.Equal(t, 2, history.Revisions[0].Number)
	require.Equal(t, "bump", history.Revisions[0].Message)
	require.Equal(t, "1", history.Revisions[1].Env["A"])
}

func Test_ASecretValueNeverComesBack(t *testing.T) {
	_, p := setupPlaces(t)
	p.bob.MustJSON(t, http.MethodPut, "/api/v1/config/places-api/dev/secrets/DB_PASSWORD", map[string]string{"value": secretValue}, http.StatusOK, nil)

	reads := []string{
		"/api/v1/config/places-api/dev", "/api/v1/config/places-api/dev/revisions",
		"/api/v1/config/places-api/dev/secrets", "/api/v1/audit", "/api/v1/audit?service=places-api",
	}
	for _, path := range reads {
		resp := p.root.Do(t, http.MethodGet, path, nil)
		require.Equal(t, http.StatusOK, resp.Status, path)
		require.NotContains(t, resp.Body, secretValue, path)
	}
	current := p.bob.Do(t, http.MethodGet, "/api/v1/config/places-api/dev", nil)
	require.Contains(t, current.Body, `"secrets":["DB_PASSWORD"]`)
}

func Test_TwoServicesCannotShareAHost(t *testing.T) {
	_, p := setupPlaces(t)
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/services", map[string]string{"slug": "places-web", "name": "Web"}, http.StatusCreated, nil)
	spec := func(host string) map[string]any {
		return map[string]any{"spec": map[string]any{"port": 8080, "health_path": "/healthz", "host": host, "memory_mb": 256, "cpu_millis": 250, "replicas": 1}}
	}

	first := p.bob.Do(t, http.MethodPost, "/api/v1/config/places-api/dev/revisions", spec("places.kalz.one"))
	second := p.bob.Do(t, http.MethodPost, "/api/v1/config/places-web/dev/revisions", spec("places.kalz.one"))
	foreign := p.bob.Do(t, http.MethodPost, "/api/v1/config/places-web/dev/revisions", spec("places.example.com"))

	require.Equal(t, http.StatusCreated, first.Status, first.Body)
	require.Equal(t, http.StatusConflict, second.Status, second.Body)
	require.Equal(t, http.StatusBadRequest, foreign.Status, foreign.Body)
}

func Test_TheLastMaintainerCannotLeave(t *testing.T) {
	_, p := setupPlaces(t)

	demote := p.mia.Do(t, http.MethodPut, "/api/v1/services/places-api/members/mia", map[string]string{"role": "dev"})
	bobPromotes := p.bob.Do(t, http.MethodPut, "/api/v1/services/places-api/members/bob", map[string]string{"role": "maintainer"})

	require.Equal(t, http.StatusConflict, demote.Status, demote.Body)
	require.Contains(t, demote.Body, "err_last_maintainer")
	require.Equal(t, http.StatusForbidden, bobPromotes.Status)
}

func Test_TheAuditLogRecordsWhoDidWhat(t *testing.T) {
	_, p := setupPlaces(t)
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/config/places-api/dev/revisions", map[string]any{"set_env": map[string]string{"A": "1"}}, http.StatusCreated, nil)
	var audit struct {
		Events []struct {
			Actor       string `json:"actor"`
			Action      string `json:"action"`
			Environment string `json:"environment"`
		} `json:"items"`
	}

	p.bob.MustJSON(t, http.MethodGet, "/api/v1/audit?service=places-api", nil, http.StatusOK, &audit)

	actions := []string{}
	for _, e := range audit.Events {
		actions = append(actions, e.Actor+":"+e.Action)
	}
	require.Equal(t, "bob:config.revised", actions[0])
	require.Contains(t, strings.Join(actions, ","), "mia:service.member_put")
	require.Contains(t, strings.Join(actions, ","), "mia:service.created")
	require.Equal(t, "dev", audit.Events[0].Environment)
}
