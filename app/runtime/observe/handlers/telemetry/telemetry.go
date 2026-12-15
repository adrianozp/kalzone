package telemetry

import (
	"context"
	"io"
	"strings"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	telemetryUsecase "github.com/adrianozp/kalzone/app/runtime/observe/usecases/telemetry"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/gin-gonic/gin"
)

const (
	Prefix       = "/telemetry"
	requestLimit = 1 << 20
)

type Telemetry interface {
	Loki(ctx context.Context, r telemetryUsecase.LokiRequest) (entities.TelemetryAnswer, error)
}

type TelemetryHandler struct {
	telemetry Telemetry
}

func NewTelemetryHandler(telemetry Telemetry) TelemetryHandler {
	return TelemetryHandler{telemetry: telemetry}
}

func RegisterTelemetryRoutes(public httpserver.Public, h TelemetryHandler) {
	public.Any(Prefix+"/all/loki/*path", h.Loki)
}

func (h TelemetryHandler) Loki(c *gin.Context) {
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, requestLimit))
	if err != nil {
		httperror.Abort(c, apperror.Invalid("the body could not be read"))
		return
	}
	call := entities.LokiCall{
		Method: c.Request.Method, Path: c.Param("path"), RawQuery: c.Request.URL.RawQuery,
		ContentType: c.GetHeader("Content-Type"), Body: body,
	}
	answer, err := h.telemetry.Loki(c.Request.Context(), telemetryUsecase.LokiRequest{Token: bearer(c), Call: call})
	respond(c, answer, err)
}

func bearer(c *gin.Context) string {
	return strings.TrimPrefix(c.GetHeader("Authorization"), "Bearer ")
}

func respond(c *gin.Context, answer entities.TelemetryAnswer, err error) {
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Data(answer.Status, answer.ContentType, answer.Body)
}
