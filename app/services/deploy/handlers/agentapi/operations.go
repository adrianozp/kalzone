package agentapi

import (
	"net/http"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/pkg/agentapi"
	"github.com/gin-gonic/gin"
)

func (h AgentAPIHandler) ClaimOperation(c *gin.Context) {
	op, claimed, err := h.operations.ClaimOperation(c.Request.Context(), agentName(c))
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	if !claimed {
		c.Status(http.StatusNoContent)
		return
	}
	c.JSON(http.StatusOK, operationToWire(op))
}

func (h AgentAPIHandler) FinishOperation(c *gin.Context) {
	var body agentapi.OperationFinish
	if !httperror.BindJSON(c, &body) {
		return
	}
	if err := h.operations.FinishOperation(c.Request.Context(), agentName(c), c.Param("id"), body.Error); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func operationToWire(op workloads.Operation) agentapi.Operation {
	return agentapi.Operation{
		ID: op.ID, Workload: op.Workload, Kind: string(op.Kind), CPUMillis: op.CPUMillis, MemoryMB: op.MemoryMB,
	}
}
