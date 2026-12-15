package agentapi

import (
	"context"
	"crypto/subtle"
	"net/http"
	"regexp"
	"strings"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/gin-gonic/gin"
)

const agentKey = "platform.agent"

var namePattern = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{0,62}$`)

var (
	errNoAgents   = apperror.New(apperror.CodeNotConfigured, "agents are not configured on this control plane")
	errAgentToken = apperror.New(apperror.CodeUnauthenticated, "invalid agent token")
	errAgentName  = apperror.Invalid("X-Agent-Name must be a lowercase host name")
)

type Execution interface {
	Claim(ctx context.Context, agent string) (entities.Workload, bool, error)
	Report(ctx context.Context, agent, deploymentID string, lines []string) error
	Finish(ctx context.Context, agent, deploymentID string, succeeded bool, message string, failure *entities.Failure) (entities.Deployment, error)
	Desired(ctx context.Context) ([]entities.Desired, error)
	Drift(ctx context.Context, agent string, drift entities.Drift) (entities.Deployment, bool, error)
}

type Registry interface {
	Heartbeat(ctx context.Context, name, version string) error
	ReportStatus(ctx context.Context, agent string, at time.Time, snapshots []workloads.Snapshot) error
}

type Platform interface {
	ReportPlatform(ctx context.Context, agent string, at time.Time, c workloads.PlatformComponent) error
}

type Operations interface {
	ClaimOperation(ctx context.Context, agent string) (workloads.Operation, bool, error)
	FinishOperation(ctx context.Context, agent, id, failure string) error
}

type AgentAPIHandler struct {
	token      []byte
	execution  Execution
	registry   Registry
	platform   Platform
	operations Operations
}

func NewAgentAPIHandler(cfg config.Config, execution Execution, registry Registry, platform Platform, operations Operations) AgentAPIHandler {
	return AgentAPIHandler{token: []byte(cfg.Agent.Token), execution: execution, registry: registry, platform: platform, operations: operations}
}

func (h AgentAPIHandler) authenticate(c *gin.Context) {
	if len(h.token) == 0 {
		httperror.Abort(c, errNoAgents)
		return
	}
	sent, _ := strings.CutPrefix(c.GetHeader("Authorization"), "Bearer ")
	if subtle.ConstantTimeCompare([]byte(sent), h.token) != 1 {
		httperror.Abort(c, errAgentToken)
		return
	}
	name := c.GetHeader(agentapi.NameHeader)
	if !namePattern.MatchString(name) {
		httperror.Abort(c, errAgentName)
		return
	}
	if err := h.registry.Heartbeat(c.Request.Context(), name, c.GetHeader(agentapi.VersionHeader)); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Set(agentKey, name)
}

func agentName(c *gin.Context) string {
	return c.GetString(agentKey)
}

func (h AgentAPIHandler) Claim(c *gin.Context) {
	w, claimed, err := h.execution.Claim(c.Request.Context(), agentName(c))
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
	if err := h.execution.Report(c.Request.Context(), agentName(c), c.Param("id"), body.Lines); err != nil {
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
	if _, err := h.execution.Finish(c.Request.Context(), agentName(c), c.Param("id"), body.Succeeded, body.Message, failureOf(body.Failure)); err != nil {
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
	_, created, err := h.execution.Drift(c.Request.Context(), agentName(c), entities.Drift(body))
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

func RegisterAgentAPIRoutes(public httpserver.Public, h AgentAPIHandler) {
	group := public.Group("/agent/v1", h.authenticate)
	group.POST("/claim", h.Claim)
	group.POST("/operations/claim", h.ClaimOperation)
	group.POST("/operations/:id/finish", h.FinishOperation)
	group.POST("/deployments/:id/events", h.Events)
	group.POST("/deployments/:id/finish", h.Finish)
	group.GET("/desired", h.Desired)
	group.POST("/drift", h.Drift)
	group.POST("/status", h.Status)
	group.PUT("/platform/:name", h.Platform)
}
