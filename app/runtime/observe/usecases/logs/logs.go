package logs

import (
	"context"
	"regexp"
	"strconv"
	"time"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/observe/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
)

type Services interface {
	FindService(ctx context.Context, slug string) (entities.LogSource, error)
}

type Authorizer interface {
	Can(ctx context.Context, a actor.Actor, action authz.Action, r authz.Resource) error
}

type Loki interface {
	LogLines(ctx context.Context, uid, query string, start, end time.Time, limit int) ([]entities.LogLine, error)
}

type LogsUsecase struct {
	services Services
	authz    Authorizer
	loki     Loki
	uid      string
}

func NewLogsUsecase(services Services, authz Authorizer, loki Loki, uid string) LogsUsecase {
	return LogsUsecase{services: services, authz: authz, loki: loki, uid: uid}
}

func (u LogsUsecase) Read(ctx context.Context, a actor.Actor, serviceSlug, environment string, q Query) ([]entities.LogLine, error) {
	service, err := u.services.FindService(ctx, serviceSlug)
	if err != nil {
		return nil, err
	}
	end := clock.Now()
	if err := u.authz.Can(ctx, a, authz.ReadLogs, authz.Resource{ServiceID: service.ID, Environment: environment}); err != nil {
		return nil, err
	}
	return u.loki.LogLines(ctx, u.uid, logQL(service.Slug, environment, q), end.Add(-q.Since), end, q.Limit)
}

func logQL(serviceSlug, environment string, q Query) string {
	colour := "(blue|green)"
	if q.Colour != "" {
		colour = q.Colour
	}
	selector := "{container=~" + strconv.Quote(regexp.QuoteMeta(serviceSlug+"-"+environment)+"-"+colour) + "}"
	return selector + contains(q.Contains)
}

func contains(text string) string {
	if text == "" {
		return ""
	}
	return " |= " + strconv.Quote(text)
}
