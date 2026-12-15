package incidents

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/page"
)

var (
	errNotVisible = apperror.NotFound("incident not found").WithHint("list incidents with GET /api/v1/incidents")
	errBadStatus  = apperror.Invalid("status must be investigating, fixed, escalated or failed").WithField("status").
			WithHint("leave status out to list every incident")
)

func (u IncidentsUsecase) GetFor(ctx context.Context, a actor.Actor, id string) (entities.Incident, error) {
	i, err := u.store.Get(ctx, id)
	if err != nil {
		return entities.Incident{}, err
	}
	if !a.Sees(i.ServiceID) {
		return entities.Incident{}, errNotVisible
	}
	return i, nil
}

func (u IncidentsUsecase) PageFor(ctx context.Context, a actor.Actor, serviceSlug string, status entities.Status, p page.Request) (page.Page[entities.Incident], error) {
	filter, err := u.filterFor(ctx, a, serviceSlug, status, p)
	if err != nil {
		return page.Page[entities.Incident]{}, err
	}
	list, err := u.store.List(ctx, filter)
	return page.Cut(list, p, incidentKey), err
}

func (u IncidentsUsecase) filterFor(ctx context.Context, a actor.Actor, serviceSlug string, status entities.Status, p page.Request) (entities.Filter, error) {
	if status != "" && status != entities.Investigating && !status.Final() {
		return entities.Filter{}, errBadStatus
	}
	before, beforeID, err := p.Time()
	if err != nil {
		return entities.Filter{}, err
	}
	serviceIDs, all := a.ServiceScope()
	f := entities.Filter{ServiceIDs: serviceIDs, AllServices: all, Status: status, Before: before, BeforeID: beforeID, Limit: p.Fetch()}
	if serviceSlug == "" {
		return f, nil
	}
	f.ServiceID, err = u.catalog.FindService(ctx, serviceSlug)
	return f, err
}

func incidentKey(i entities.Incident) string {
	return page.TimeKey(i.StartedAt, i.ID)
}
