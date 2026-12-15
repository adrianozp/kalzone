package incidents

import (
	"context"
	"strings"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/uuid"
)

type Draft struct {
	Service     string
	Environment string
	Alert       string
	Services    []string
}

var (
	errAlert = apperror.Invalid("alert is required and at most 255 characters").WithField("alert").
			WithHint("send the alert name, for example \"HighErrorRate\"")
	errForeignService = apperror.Invalid("services names a service you have no role on").WithField("services").
				WithHint("send only slugs of services you have a role on; list them with GET /api/v1/services")
)

func (u IncidentsUsecase) Start(ctx context.Context, a actor.Actor, d Draft) (entities.Incident, error) {
	serviceID, err := u.admit(ctx, a, d)
	if err != nil {
		return entities.Incident{}, err
	}
	i := entities.Incident{
		ID: uuid.NewUUID(), ServiceID: serviceID, Environment: d.Environment, Alert: d.Alert, Services: append([]string{}, d.Services...),
		Status: entities.Investigating, Actions: []string{}, TokenID: a.Token.ID, StartedAt: now(),
	}
	if err := u.store.Create(ctx, i); err != nil {
		return entities.Incident{}, err
	}
	u.publish(ctx, a, "incident.created", i)
	return i, nil
}

func (u IncidentsUsecase) admit(ctx context.Context, a actor.Actor, d Draft) (string, error) {
	if err := checkAlert(d.Alert); err != nil {
		return "", err
	}
	serviceID, err := u.catalog.FindService(ctx, d.Service)
	if err != nil {
		return "", err
	}
	if err := u.allowed(ctx, a, serviceID, d.Environment); err != nil {
		return "", err
	}
	return serviceID, u.checkScope(ctx, a, d)
}

func checkAlert(alert string) error {
	if strings.TrimSpace(alert) == "" || len(alert) > entities.MaxAlertLength {
		return errAlert
	}
	return nil
}

func (u IncidentsUsecase) checkScope(ctx context.Context, a actor.Actor, d Draft) error {
	if err := u.catalog.EnvironmentExists(ctx, d.Environment); err != nil {
		return err
	}
	for _, slug := range d.Services {
		id, err := u.catalog.FindService(ctx, slug)
		if err != nil {
			return err
		}
		if !a.Sees(id) {
			return errForeignService
		}
	}
	return nil
}
