package tests

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/agent"
	"github.com/adrianozp/kalzone/internal/integration"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/stretchr/testify/require"
)

type recordingRuntime struct {
	ran      []agentapi.Operation
	applied  []agentapi.Workload
	observed agent.Observed
}

func (r *recordingRuntime) Apply(_ context.Context, w agentapi.Workload, out io.Writer) error {
	r.applied = append(r.applied, w)
	fmt.Fprintln(out, "deployctl: "+w.Name+" is live")
	return nil
}

func (r *recordingRuntime) Run(_ context.Context, op agentapi.Operation) error {
	r.ran = append(r.ran, op)
	return nil
}

func (r *recordingRuntime) Observe(context.Context, string) (agent.Observed, error) {
	return r.observed, nil
}

func (r *recordingRuntime) Inspect(_ context.Context, container string) (agentapi.Container, error) {
	if container == r.observed.Container.Name {
		return r.observed.Container, nil
	}
	return agentapi.Container{}, nil
}

func (r *recordingRuntime) Platform(context.Context, string) (agentapi.PlatformReport, bool, error) {
	return agentapi.PlatformReport{}, false, nil
}

func (r *recordingRuntime) Logs(context.Context, string, int) ([]string, error) {
	return []string{"boot", "crash"}, nil
}

func realAgent(s *integration.Suite, runtime agent.Runtime) agent.Agent {
	cfg := agent.Config{PlatformURL: s.Server.URL, Token: integration.AgentToken, Name: "vps-1", Version: "test"}
	return agent.New(cfg, agent.NewClient(cfg), runtime)
}

func Test_TheAgentDeploysAndThenHealsDrift(t *testing.T) {
	s, p := setupPlaces(t)
	releaseID := builtRelease(t, s, p)
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/deployments", map[string]string{"service": "places-api", "environment": "dev", "release": releaseID}, http.StatusAccepted, nil)
	runtime := &recordingRuntime{}
	a := realAgent(s, runtime)

	require.True(t, a.WorkOnce(context.Background()))
	require.Equal(t, 1, a.ReconcileOnce(context.Background()))
	require.True(t, a.WorkOnce(context.Background()))

	require.Len(t, runtime.applied, 2)
	var history struct {
		Deployments []deploymentView `json:"items"`
	}
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/deployments?service=places-api&env=dev", nil, http.StatusOK, &history)
	require.Equal(t, "reconcile", history.Deployments[0].Trigger)
	require.Equal(t, "succeeded", history.Deployments[0].Status)
	require.Equal(t, "succeeded", history.Deployments[1].Status)
}

func Test_TheAgentClaimsAndFinishesARestart(t *testing.T) {
	s, p := setupPlaces(t)
	liveOnDev(t, s, p)
	var op, got operationView
	p.bob.MustJSON(t, http.MethodPost, "/api/v1/runtime/places-api/dev/restart", nil, http.StatusAccepted, &op)
	runtime := &recordingRuntime{}
	a := realAgent(s, runtime)

	require.True(t, a.WorkOnce(context.Background()))
	require.False(t, a.WorkOnce(context.Background()))
	p.bob.MustJSON(t, http.MethodGet, "/api/v1/operations/"+op.ID, nil, http.StatusOK, &got)

	require.Len(t, runtime.ran, 1)
	require.Equal(t, "places-api-dev", runtime.ran[0].Workload)
	require.Equal(t, "succeeded", got.Status)
}

func Test_TheAgentAPIRefusesToFinishAnUnclaimedOperation(t *testing.T) {
	s, _ := setupPlaces(t)
	require.NoError(t, mysql.NewOperationRepository(s.DB()).CreateOperation(context.Background(), workloads.Operation{
		ID: "op-2", ServiceID: "s", Environment: "dev", Workload: "places-api-dev", Kind: workloads.OperationRestart,
		Status: workloads.OperationPending, ActorID: "u", TokenID: "t", CreatedAt: time.Now().UTC(),
	}))

	resp := s.Agent(t, http.MethodPost, agentapi.OperationFinishPath("op-2"), agentapi.OperationFinish{})

	require.Equal(t, http.StatusConflict, resp.Status, resp.Body)
}

func Test_AStatusReportAloneMarksTheAgentSeen(t *testing.T) {
	s, _ := setupPlaces(t)

	resp := s.Agent(t, http.MethodPost, agentapi.StatusPath, agentapi.StatusReport{})
	agents, err := mysql.NewWorkloadRepository(s.DB()).Agents(context.Background())

	require.Equal(t, http.StatusNoContent, resp.Status, resp.Body)
	require.NoError(t, err)
	require.Len(t, agents, 1)
	require.Equal(t, "vps-1", agents[0].Name)
}

func Test_TheRuntimeAgentRoutesRefuseAWrongToken(t *testing.T) {
	s, _ := setupPlaces(t)
	headers := map[string]string{"Authorization": "Bearer wrong", "X-Agent-Name": "vps-1", "Content-Type": "application/json"}

	for _, path := range []string{agentapi.StatusPath, agentapi.OperationsClaimPath, agentapi.ClaimPath} {
		resp := s.Raw(t, http.MethodPost, path, []byte(`{}`), headers)
		require.Equal(t, http.StatusUnauthorized, resp.Status, path)
	}
}
