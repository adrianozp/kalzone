package tests

import (
	"context"
	"net/http"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/internal/integration"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/stretchr/testify/require"
)

type operationView struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Status      string `json:"status"`
	Service     string `json:"service"`
	Environment string `json:"environment"`
	MemoryMB    *int   `json:"memory_mb"`
	FinishedAt  string `json:"finished_at"`
}

func workUntilIdle(s *integration.Suite) <-chan struct{} {
	done := make(chan struct{})
	a := realAgent(s, &recordingRuntime{})
	go func() {
		defer close(done)
		for range 100 {
			if a.WorkOnce(context.Background()) {
				return
			}
			time.Sleep(100 * time.Millisecond)
		}
	}()
	return done
}

func Test_ARestartWithWaitAnswersOnceTheAgentFinished(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	done := workUntilIdle(s)
	var op operationView

	p.bob.MustJSON(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart?wait=10s", nil, http.StatusOK, &op)
	<-done

	require.Equal(t, "succeeded", op.Status)
	require.Equal(t, "restart", op.Kind)
	require.Equal(t, "places-api", op.Service)
	require.Equal(t, "dev", op.Environment)
	require.NotEmpty(t, op.FinishedAt)
}

func Test_AResizeWithWaitAnswersOnceTheAgentFinished(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	done := workUntilIdle(s)
	var op, again operationView

	p.bob.MustJSON(t, http.MethodPost, "/api/v1/runtime/places-api/dev/resize?wait=10s", map[string]int{"memory_mb": 300}, http.StatusOK, &op)
	<-done
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/operations/"+op.ID, nil, http.StatusOK, &again)

	require.Equal(t, "succeeded", op.Status)
	require.Equal(t, "resize", again.Kind)
	require.Equal(t, 300, *again.MemoryMB)
}

func Test_ARestartWithoutWaitIsAcceptedAndPending(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	var op operationView

	p.bob.MustJSON(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart", nil, http.StatusAccepted, &op)

	require.Equal(t, "pending", op.Status)
	require.NotEmpty(t, op.ID)
}

func Test_AResizeNeedsAtLeastOneLimit(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)

	empty := p.bob.Do(t, http.MethodPost, "/api/v1/runtime/places-api/dev/resize", map[string]int{})

	require.Equal(t, http.StatusBadRequest, empty.Status, empty.Body)
	require.Contains(t, empty.Body, `"field":"cpu_millis"`)
	require.Contains(t, empty.Body, "hint")
}

func Test_AResizeBeyondDoubleIsRefusedWithAHint(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)

	huge := p.bob.Do(t, http.MethodPost, "/api/v1/runtime/places-api/dev/resize", map[string]int{"memory_mb": 100000})

	require.Equal(t, http.StatusBadRequest, huge.Status, huge.Body)
	require.Contains(t, huge.Body, `"field":"memory_mb"`)
}

func Test_RestartingWhereNothingRunsConflicts(t *testing.T) {
	_, p := setupPlaces(t)

	restart := p.bob.Do(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart", nil)

	require.Equal(t, http.StatusConflict, restart.Status, restart.Body)
	require.Contains(t, restart.Body, "deploy the service")
}

func Test_RestartingDuringADeploymentConflicts(t *testing.T) {
	s, p := setupPlaces(t)
	releaseID := builtRelease(t, s, p)
	deploy := map[string]string{"service": "places-api", "environment": "dev", "release": releaseID}
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/deployments", deploy, http.StatusAccepted, nil)
	runToSuccess(t, s)
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/deployments", deploy, http.StatusAccepted, nil)

	restart := p.bob.Do(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart", nil)

	require.Equal(t, http.StatusConflict, restart.Status, restart.Body)
	require.Contains(t, restart.Body, "deployment is in progress")
}

func Test_RestartOnProdNeedsBypassAndTheRightScope(t *testing.T) {
	s, p := setupPlaces(t)
	releaseID := builtRelease(t, s, p)
	deployedToProd(t, s, p, releaseID)
	path := "/api/v1/runtime/places-api/prod/restart"

	reader := agentFor(t, s, p.mia, tokenBody("reader", "read")).Do(t, http.MethodPost, path, nil)
	protected := agentFor(t, s, p.mia, tokenBody("protected", "remediate", "protected")).Do(t, http.MethodPost, path, nil)
	healer := remediator(t, s, p).Do(t, http.MethodPost, path, nil)

	require.Equal(t, http.StatusForbidden, reader.Status, reader.Body)
	require.Contains(t, reader.Body, `"required_scope":"deploy"`)
	require.Equal(t, http.StatusForbidden, protected.Status, protected.Body)
	require.Contains(t, protected.Body, "approval")
	require.Equal(t, http.StatusAccepted, healer.Status, healer.Body)
}

func Test_ANonMemberCannotSeeAnOperation(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	var op operationView
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart", nil, http.StatusAccepted, &op)

	seen := p.eve.Do(t, http.MethodGet, "/api/v1/operations/"+op.ID, nil)

	require.Equal(t, http.StatusNotFound, seen.Status, seen.Body)
}

func Test_EveryRemediationActionIsDeclaredRemediableByItsOperations(t *testing.T) {
	s, _ := setupPlaces(t)
	byAction := map[authz.Action][]string{
		authz.Rollback: {"rollbackDeployment"}, authz.PauseQueue: {"pauseQueue", "resumeQueue"},
		authz.RestartWorkload: {"restartService"}, authz.ResizeWorkload: {"resizeService"},
		authz.RecordIncident: {"createIncident", "finishIncident"},
	}
	declared := map[string]bool{}
	for _, op := range s.Catalog.Operations() {
		declared[op.ID] = op.Also == scope.Remediate || op.Scope == scope.Remediate
	}

	for _, action := range authz.RemediationActions() {
		require.NotEmpty(t, byAction[action], "no operation mapped to %s", action)
		for _, id := range byAction[action] {
			require.True(t, declared[id], "%s must accept the remediate scope", id)
		}
	}
}
