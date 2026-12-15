package agentapi

import (
	"context"
	"net/http"

	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/internal/agentauth"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/gin-gonic/gin"
)

type Execution interface {
	Claim(ctx context.Context, agent string) (entities.Workload, bool, error)
	Report(ctx context.Context, agent, deploymentID string, lines []string) error
	Finish(ctx context.Context, agent, deploymentID string, succeeded bool, message string, failure *entities.Failure) (entities.Deployment, error)
	Desired(ctx context.Context) ([]entities.Desired, error)
	Drift(ctx context.Context, agent string, drift entities.Drift) (entities.Deployment, bool, error)
}

type AgentAPIHandler struct {
	execution Execution
}

func NewAgentAPIHandler(execution Execution) AgentAPIHandler {
	return AgentAPIHandler{execution: execution}
}

func (h AgentAPIHandler) Claim(c *gin.Context) {
	w, claimed, err := h.execution.Claim(c.Request.Context(), agentauth.Name(c))
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	if !claimed {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, toWire(w))
}

func (h AgentAPIHandler) Events(c *gin.Context) {
	var body agentapi.Events
	if !httperror.BindJSON(c, &body) {
		return
	}
	if err := h.execution.Report(c.Request.Context(), agentauth.Name(c), c.Param("id"), body.Lines); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AgentAPIHandler) Finish(c *gin.Context) {
	var body agentapi.Finish
	if !httperror.BindJSON(c, &body) {
		return
	}
	if _, err := h.execution.Finish(c.Request.Context(), agentauth.Name(c), c.Param("id"), body.Succeeded, body.Message, failureOf(body.Failure)); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func (h AgentAPIHandler) Desired(c *gin.Context) {
	desired, err := h.execution.Desired(c.Request.Context())
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	list := agentapi.DesiredList{Workloads: make([]agentapi.Desired, 0, len(desired))}
	for _, d := range desired {
		list.Workloads = append(list.Workloads, agentapi.Desired(d))
	}
	c.JSON(http.StatusOK, list)
}

func (h AgentAPIHandler) Drift(c *gin.Context) {
	var body agentapi.Drift
	if !httperror.BindJSON(c, &body) {
		return
	}
	_, created, err := h.execution.Drift(c.Request.Context(), agentauth.Name(c), entities.Drift(body))
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	c.JSON(http.StatusOK, gin.H{"reconciling": created})
}

func toWire(w entities.Workload) agentapi.Workload {
	d, cfg := w.Deployment, w.Config
	return agentapi.Workload{
		DeploymentID: d.ID, Number: d.Number, Name: w.Name, Service: w.Service, Environment: d.Environment,
		ImageRef: d.ImageRef, Version: w.Version, Strategy: string(d.Strategy), Spec: agentapi.Spec(cfg.Spec),
		Env: cfg.Env, Secrets: cfg.Secrets,
	}
}

func RegisterAgentAPIRoutes(guard agentauth.Guard, public httpserver.Public, h AgentAPIHandler) {
	group := guard.Group(public)
	group.POST("/claim", h.Claim)
	group.POST("/deployments/:id/events", h.Events)
	group.POST("/deployments/:id/finish", h.Finish)
	group.GET("/desired", h.Desired)
	group.POST("/drift", h.Drift)
}
