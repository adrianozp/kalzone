package telemetry

import (
	"context"
	"crypto/hmac"

	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

var (
	errNotConfigured = apperror.New(apperror.CodeNotConfigured, "telemetry is not configured on this platform").
				WithHint("set PLATFORM_TELEMETRY_ALL_TOKEN")
	errBadToken    = apperror.New(apperror.CodeUnauthenticated, "this token does not open the platform's telemetry")
	errPathRefused = apperror.Forbidden("this telemetry endpoint is not readable here")
)

type Catalog interface {
	Services(ctx context.Context) ([]entities.Service, error)
}

type Directory interface {
	Environments(ctx context.Context) ([]string, error)
}

type Upstream interface {
	Loki(ctx context.Context, call entities.LokiCall) (entities.TelemetryAnswer, error)
}

type TelemetryUsecase struct {
	allToken  string
	catalog   Catalog
	directory Directory
	upstream  Upstream
}

func NewTelemetryUsecase(allToken string, catalog Catalog, directory Directory, upstream Upstream) TelemetryUsecase {
	return TelemetryUsecase{allToken: allToken, catalog: catalog, directory: directory, upstream: upstream}
}

func (u TelemetryUsecase) authorize(token string) error {
	if u.allToken == "" {
		return errNotConfigured
	}
	if !hmac.Equal([]byte(u.allToken), []byte(token)) {
		return errBadToken
	}
	return nil
}
