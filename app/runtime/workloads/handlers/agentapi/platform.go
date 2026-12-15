package agentapi

import (
	"net/http"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/internal/agentauth"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/gin-gonic/gin"
)

func (h AgentAPIHandler) Platform(c *gin.Context) {
	var body agentapi.PlatformReport
	if !httperror.BindJSON(c, &body) {
		return
	}
	if err := h.platform.ReportPlatform(c.Request.Context(), agentauth.Name(c), clock.Now().UTC(), componentOf(c.Param("name"), body)); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func componentOf(name string, report agentapi.PlatformReport) entities.PlatformComponent {
	history := make([]entities.PlatformDeploy, 0, len(report.History))
	for _, d := range report.History {
		history = append(history, entities.PlatformDeploy(d))
	}
	return entities.PlatformComponent{
		Name: name, Live: entities.PlatformRelease(report.Live), Container: platformContainerOf(report.Container), History: history,
	}
}

func platformContainerOf(c agentapi.Container) entities.PlatformContainer {
	return entities.PlatformContainer{
		Found: c.Found, Name: c.Name, State: c.State, Health: c.Health, Restarts: c.Restarts,
		StartedAt: c.StartedAt.UTC(), MemoryLimitMB: c.MemoryLimitMB,
	}
}
