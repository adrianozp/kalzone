package agentapi

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/internal/agentauth"
	"github.com/adrianozp/kalzone/internal/httpserver"
)

type Agents interface {
	ReportStatus(ctx context.Context, agent string, at time.Time, snapshots []entities.Snapshot) error
}

type Platform interface {
	ReportPlatform(ctx context.Context, agent string, at time.Time, c entities.PlatformComponent) error
}

type Operations interface {
	ClaimOperation(ctx context.Context, agent string) (entities.Operation, bool, error)
	FinishOperation(ctx context.Context, agent, id, failure string) error
}

type AgentAPIHandler struct {
	agents     Agents
	platform   Platform
	operations Operations
}

func NewAgentAPIHandler(agents Agents, platform Platform, operations Operations) AgentAPIHandler {
	return AgentAPIHandler{agents: agents, platform: platform, operations: operations}
}

func RegisterAgentAPIRoutes(guard agentauth.Guard, public httpserver.Public, h AgentAPIHandler) {
	group := guard.Group(public)
	group.POST("/status", h.Status)
	group.PUT("/platform/:name", h.Platform)
	group.POST("/operations/claim", h.ClaimOperation)
	group.POST("/operations/:id/finish", h.FinishOperation)
}
