package runtime

import (
	"context"
	"net/http"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/runtime"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver/wait"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type OperationDTO struct {
	ID          string     `json:"id"`
	Kind        string     `json:"kind" enum:"restart,resize"`
	Status      string     `json:"status" enum:"pending,in_progress,succeeded,failed"`
	Service     string     `json:"service"`
	Environment string     `json:"environment"`
	CPUMillis   *int       `json:"cpu_millis,omitempty" description:"the requested CPU limit; 0 means no limit"`
	MemoryMB    *int       `json:"memory_mb,omitempty"`
	Error       string     `json:"error,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	FinishedAt  *time.Time `json:"finished_at,omitempty"`
}

type resizeDTO struct {
	CPUMillis *int `json:"cpu_millis,omitempty" minimum:"0" description:"the CPU limit in millicores; 0 means no limit"`
	MemoryMB  *int `json:"memory_mb,omitempty" minimum:"1" description:"the memory limit in MB"`
}

type operationParams struct {
	ID string `path:"id"`
}

func toOperationDTO(o workloads.Operation) OperationDTO {
	return OperationDTO{
		ID: o.ID, Kind: string(o.Kind), Status: string(o.Status), Service: o.Service, Environment: o.Environment,
		CPUMillis: o.CPUMillis, MemoryMB: o.MemoryMB, Error: o.Error, CreatedAt: o.CreatedAt, FinishedAt: o.FinishedAt,
	}
}

func operationRoutes(h RuntimeHandler) []apispec.Operation {
	return []apispec.Operation{
		{ID: "restartService", Method: http.MethodPost, Path: "/runtime/:service/:env/restart",
			Summary: "Restart the live container of a service in one environment, without redeploying",
			Scope:   scope.Deploy, Also: scope.Remediate, Waits: true, Params: runtimeParams{}, Status: http.StatusAccepted, Response: OperationDTO{}, Handler: h.Restart},
		{ID: "resizeService", Method: http.MethodPost, Path: "/runtime/:service/:env/resize",
			Summary: "Change the CPU or memory limit of the live container in place, up to twice the current limit",
			Scope:   scope.Deploy, Also: scope.Remediate, Waits: true, Params: runtimeParams{}, Body: resizeDTO{}, Status: http.StatusAccepted, Response: OperationDTO{}, Handler: h.Resize},
		{ID: "getOperation", Method: http.MethodGet, Path: "/operations/:id", Summary: "Show a restart or resize and whether it finished",
			Scope: scope.Read, Waits: true, Params: operationParams{}, Status: http.StatusOK, Response: OperationDTO{}, Handler: h.GetOperation},
	}
}

func (h RuntimeHandler) Restart(c *gin.Context) {
	d, ok := wait.Duration(c)
	if !ok {
		return
	}
	op, err := h.runtime.Restart(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("env"))
	h.started(c, d, op, err)
}

func (h RuntimeHandler) Resize(c *gin.Context) {
	d, ok := wait.Duration(c)
	var body resizeDTO
	if !ok || !httperror.BindStrict(c, &body) {
		return
	}
	request := runtime.ResizeRequest{CPUMillis: body.CPUMillis, MemoryMB: body.MemoryMB}
	op, err := h.runtime.Resize(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("env"), request)
	h.started(c, d, op, err)
}

func (h RuntimeHandler) GetOperation(c *gin.Context) {
	d, ok := wait.Duration(c)
	if !ok {
		return
	}
	wait.Read(c, h.waiter, d, h.reread(c, c.Param("id")), finalOperation)
}

func (h RuntimeHandler) started(c *gin.Context, d time.Duration, op workloads.Operation, err error) {
	wait.Started(c, h.waiter, d, toOperationDTO(op), err, h.reread(c, op.ID), finalOperation)
}

func (h RuntimeHandler) reread(c *gin.Context, id string) wait.Load[OperationDTO] {
	a := requestctx.ActorFrom(c)
	return func(ctx context.Context) (OperationDTO, error) {
		op, err := h.runtime.Operation(ctx, a, id)
		return toOperationDTO(op), err
	}
}

func finalOperation(dto OperationDTO) bool {
	return dto.Status == string(workloads.OperationSucceeded) || dto.Status == string(workloads.OperationFailed)
}
