package tests

import (
	"net/http"
	"net/url"
	"testing"

	"github.com/adrianozp/kalzone/internal/integration"
	"github.com/stretchr/testify/require"
)

func remediator(t *testing.T, s *integration.Suite, p people) *integration.Client {
	t.Helper()
	body := map[string]any{"name": "healer", "scopes": []string{"read", "remediate", "protected"}, "bypass": true}
	return agentFor(t, s, p.root, body)
}

func deployedToProd(t *testing.T, s *integration.Suite, p people, releaseID string) string {
	t.Helper()
	p.mia.MustJSON(t, http.MethodPost, "/api/v1/deployments", map[string]string{"service": "places-api", "environment": "prod", "release": releaseID}, http.StatusAccepted, nil)
	return runToSuccess(t, s).DeploymentID
}

func Test_RemediateToken_RollsBackButCannotDeploy(t *testing.T) {
	s, p := setupQueue(t)
	releaseID := builtRelease(t, s, p)
	deploymentID := deployedToProd(t, s, p, releaseID)
	createQueue(t, p.mia, "prod", http.StatusCreated)
	agent := remediator(t, s, p)
	queue := "/api/v1/queues/prod/place-import"

	rollback := agent.Do(t, http.MethodPost, "/api/v1/deployments/"+deploymentID+"/rollback", nil)
	deploy := deployVia(t, agent, releaseID, "prod")
	pause := agent.Do(t, http.MethodPost, queue+"/pause", nil)
	resume := agent.Do(t, http.MethodPost, queue+"/resume", nil)
	purge := agent.Do(t, http.MethodDelete, queue+"/dead", nil)
	revise := agent.Do(t, http.MethodPost, "/api/v1/config/places-api/prod/revisions", map[string]any{"set_env": map[string]string{"A": "1"}})

	require.Equal(t, http.StatusAccepted, rollback.Status, rollback.Body)
	require.Equal(t, http.StatusForbidden, deploy.Status, deploy.Body)
	require.Contains(t, deploy.Body, `"required_scope":"deploy"`)
	require.Equal(t, http.StatusOK, pause.Status, pause.Body)
	require.Equal(t, http.StatusOK, resume.Status, resume.Body)
	require.Equal(t, http.StatusForbidden, purge.Status, purge.Body)
	require.Equal(t, http.StatusForbidden, revise.Status, revise.Body)
}

func Test_RemediateToken_AnApprovedRollbackStillRuns(t *testing.T) {
	s, p := setupPlaces(t)
	deploymentID := deployedToProd(t, s, p, builtRelease(t, s, p))
	agent := agentFor(t, s, p.mia, tokenBody("healer", "read", "remediate", "protected"))
	var asked pendingChange
	var settled requestView

	agent.MustJSON(t, http.MethodPost, "/api/v1/deployments/"+deploymentID+"/rollback", nil, http.StatusAccepted, &asked)
	approved := decide(t, p.mia, asked, "approve", url.Values{})
	agent.MustJSON(t, http.MethodGet, asked.Poll+"?wait=5s", nil, http.StatusOK, &settled)

	require.Equal(t, "change_request", asked.Kind)
	require.Equal(t, http.StatusNoContent, approved.Status, approved.Body)
	require.Equal(t, "executed", settled.Status)
}
