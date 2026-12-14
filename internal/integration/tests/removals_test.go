package tests

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/klzn-labs/kalzone/pkg/agentapi"
	"github.com/stretchr/testify/require"
)

var placesDev = map[string]string{"service": "places-api", "environment": "dev"}

func Test_AServiceTakenOutOfAnEnvironmentStopsAndComesBackWithADeploy(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	var removal deploymentView

	p.bob.MustJSON(t, http.MethodPost, "/api/v1/deployments/removals", placesDev, http.StatusAccepted, &removal)
	removed := runToSuccess(t, s)
	desiredWhileOut := s.Agent(t, http.MethodGet, agentapi.DesiredPath, nil)
	service := p.bob.Do(t, http.MethodGet, "/api/v1/services/places-api", nil)
	again := p.bob.Do(t, http.MethodPost, "/api/v1/deployments/removals", placesDev)
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/deployments", map[string]string{"service": "places-api", "environment": "dev", "release": "latest"}, http.StatusAccepted, nil)
	back := runToSuccess(t, s)

	require.Equal(t, "manual", removal.Trigger)
	require.Equal(t, "remove", removed.Strategy)
	require.Equal(t, removal.ID, removed.DeploymentID)
	require.NotContains(t, desiredWhileOut.Body, "places-api")
	require.Equal(t, http.StatusOK, service.Status, service.Body)
	require.Equal(t, http.StatusConflict, again.Status, again.Body)
	require.Equal(t, "bluegreen", back.Strategy)
}

func Test_NothingRunningCannotBeTakenOut(t *testing.T) {
	_, p := setupPlaces(t)

	resp := p.bob.Do(t, http.MethodPost, "/api/v1/deployments/removals", placesDev)

	require.Equal(t, http.StatusBadRequest, resp.Status, resp.Body)
	require.Contains(t, resp.Body, "nothing is live there yet")
}

func Test_TakingAServiceOutOfProdWaitsForAHuman(t *testing.T) {
	s, p := setupPlaces(t)
	p.mia.MustJSON(t, http.MethodPost, "/api/v1/deployments", map[string]string{"service": "places-api", "environment": "prod", "release": builtRelease(t, s, p)}, http.StatusAccepted, nil)
	runToSuccess(t, s)
	agent := prodAgent(t, s, p)

	pending := ask(t, agent, http.MethodPost, "/api/v1/deployments/removals", map[string]string{"service": "places-api", "environment": "prod"})
	_, nothingToClaim := claim(t, s)
	approved := decide(t, p.mia, pending, "approve", url.Values{})
	removal, claimed := claim(t, s)

	require.Equal(t, "change_request", pending.Kind)
	require.Equal(t, http.StatusNoContent, nothingToClaim)
	require.Equal(t, http.StatusNoContent, approved.Status, approved.Body)
	require.Equal(t, http.StatusOK, claimed)
	require.Equal(t, "places-api-prod", removal.Name)
	require.Equal(t, "remove", removal.Strategy)
}

func Test_ADevCannotTakeAServiceOutOfProd(t *testing.T) {
	s, p := setupPlaces(t)
	p.mia.MustJSON(t, http.MethodPost, "/api/v1/deployments", map[string]string{"service": "places-api", "environment": "prod", "release": builtRelease(t, s, p)}, http.StatusAccepted, nil)
	runToSuccess(t, s)

	resp := p.bob.Do(t, http.MethodPost, "/api/v1/deployments/removals", map[string]string{"service": "places-api", "environment": "prod"})

	require.Equal(t, http.StatusForbidden, resp.Status, resp.Body)
}
