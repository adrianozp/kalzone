package incidents_test

import (
	"context"
	"strings"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/app/runtime/incident/usecases/incidents"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

var healer = actor.Actor{UserID: "u-ana", Login: "ana", Services: []string{"s-places-api", "s-places-worker"}, Token: actor.Token{ID: "tok-1"}}

type store struct{ byID map[string]entities.Incident }

func (s *store) Create(_ context.Context, i entities.Incident) error {
	s.byID[i.ID] = i
	return nil
}

func (s *store) Get(_ context.Context, id string) (entities.Incident, error) {
	i, ok := s.byID[id]
	if !ok {
		return entities.Incident{}, apperror.NotFound("incident not found")
	}
	return i, nil
}

func (s *store) Finish(_ context.Context, i entities.Incident) error {
	s.byID[i.ID] = i
	return nil
}

func (s *store) List(context.Context, entities.Filter) ([]entities.Incident, error) {
	return nil, nil
}

type catalog struct{}

func (catalog) FindService(_ context.Context, slug string) (string, error) { return "s-" + slug, nil }

func (catalog) EnvironmentExists(_ context.Context, slug string) error {
	if slug == "prod" {
		return nil
	}
	return apperror.NotFound("environment not found")
}

type policy struct{ err error }

func (p policy) Gate(context.Context, actor.Actor, authz.Action, authz.Resource) (authz.Gate, error) {
	return authz.Open, p.err
}

type recorder struct{ events []events.Event }

func (r *recorder) Publish(_ context.Context, e events.Event) { r.events = append(r.events, e) }

func fixture(denied error) (incidents.IncidentsUsecase, *store, *recorder) {
	s, r := &store{byID: map[string]entities.Incident{}}, &recorder{}
	return incidents.NewIncidentsUsecase(s, catalog{}, policy{err: denied}, r), s, r
}

func draft() incidents.Draft {
	return incidents.Draft{Service: "places-api", Environment: "prod", Alert: "HighErrorRate", Services: []string{"places-worker"}}
}

func Test_Start_RecordsAnInvestigationWithTheTokenAndAudits(t *testing.T) {
	u, s, r := fixture(nil)

	i, err := u.Start(ctx, healer, draft())

	require.NoError(t, err)
	require.Equal(t, entities.Investigating, i.Status)
	require.Equal(t, "s-places-api", i.ServiceID)
	require.Equal(t, "tok-1", i.TokenID)
	require.Equal(t, i, s.byID[i.ID])
	require.Equal(t, "incident.created", r.events[0].Action)
}

func Test_Start_StoresNoRelatedServicesAsAnEmptyList(t *testing.T) {
	u, _, _ := fixture(nil)
	d := draft()
	d.Services = nil

	i, err := u.Start(ctx, healer, d)

	require.NoError(t, err)
	require.Equal(t, []string{}, i.Services)
}

func Test_Start_RefusesARelatedServiceWithoutARole(t *testing.T) {
	u, _, _ := fixture(nil)
	d := draft()
	d.Services = []string{"places-worker", "billing"}

	_, err := u.Start(ctx, healer, d)

	require.ErrorIs(t, err, apperror.Invalid(""))
	require.Equal(t, "services", err.(*apperror.AppError).Field)
}

func Test_Start_RefusesAnUnknownEnvironmentAndABlankAlert(t *testing.T) {
	u, _, _ := fixture(nil)
	elsewhere, blank := draft(), draft()
	elsewhere.Environment, blank.Alert = "mars", "  "

	_, unknown := u.Start(ctx, healer, elsewhere)
	_, empty := u.Start(ctx, healer, blank)

	require.ErrorIs(t, unknown, apperror.NotFound(""))
	require.ErrorIs(t, empty, apperror.Invalid(""))
}

func Test_Start_StopsWhenTheActorMayNotRecord(t *testing.T) {
	u, s, _ := fixture(apperror.Forbidden("no role"))

	_, err := u.Start(ctx, healer, draft())

	require.Equal(t, apperror.CodeForbidden, apperror.CodeOf(err))
	require.Empty(t, s.byID)
}

func Test_Finish_ClosesOnceAndAudits(t *testing.T) {
	u, _, r := fixture(nil)
	i, _ := u.Start(ctx, healer, draft())
	outcome := incidents.Outcome{Status: entities.Fixed, Report: "restarted", Actions: []string{"restart places-api"}}

	done, err := u.Finish(ctx, healer, i.ID, outcome)
	_, again := u.Finish(ctx, healer, i.ID, outcome)

	require.NoError(t, err)
	require.Equal(t, entities.Fixed, done.Status)
	require.NotNil(t, done.EndedAt)
	require.ErrorIs(t, again, apperror.Conflict(""))
	require.Equal(t, "incident.finished", r.events[1].Action)
}

func Test_Finish_RefusesBadOutcomes(t *testing.T) {
	u, _, _ := fixture(nil)
	i, _ := u.Start(ctx, healer, draft())
	tooMany := make([]string, 21)
	cases := map[string]incidents.Outcome{
		"status":  {Status: entities.Investigating},
		"report":  {Status: entities.Fixed, Report: strings.Repeat("x", 16*1024+1)},
		"actions": {Status: entities.Fixed, Actions: tooMany},
	}
	longAction := incidents.Outcome{Status: entities.Fixed, Actions: []string{strings.Repeat("x", 501)}}

	for field, outcome := range cases {
		_, err := u.Finish(ctx, healer, i.ID, outcome)
		require.Equal(t, field, err.(*apperror.AppError).Field)
	}
	_, err := u.Finish(ctx, healer, i.ID, longAction)
	require.Equal(t, "actions", err.(*apperror.AppError).Field)
}

func Test_GetFor_HidesTheIncidentOfAServiceWithoutARole(t *testing.T) {
	u, _, _ := fixture(nil)
	i, _ := u.Start(ctx, healer, draft())
	stranger := actor.Actor{UserID: "u-eve", Services: []string{"s-places-worker"}}

	_, err := u.GetFor(ctx, stranger, i.ID)

	require.ErrorIs(t, err, apperror.NotFound(""))
}
