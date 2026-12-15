package services_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()
var ana = actor.Actor{UserID: "ana", Services: []string{"s1", "s2"}, Login: "ana"}

type store struct{ bySlug map[string]entities.Service }

func (s *store) Create(_ context.Context, svc entities.Service) error {
	s.bySlug[svc.Slug] = svc
	return nil
}

func (s *store) Update(_ context.Context, svc entities.Service) error {
	s.bySlug[svc.Slug] = svc
	return nil
}

func (s *store) FindBySlug(_ context.Context, slug string) (entities.Service, error) {
	svc, ok := s.bySlug[slug]
	if !ok || svc.DeletedAt != nil {
		return entities.Service{}, apperror.NotFound("service not found")
	}
	return svc, nil
}

func (s *store) FindByID(_ context.Context, id string) (entities.Service, error) {
	for _, svc := range s.bySlug {
		if svc.ID == id && svc.DeletedAt == nil {
			return svc, nil
		}
	}
	return entities.Service{}, apperror.NotFound("service not found")
}
func (s *store) List(context.Context, entities.ServiceFilter) ([]entities.Service, error) {
	return nil, nil
}

type owners struct{ granted []string }

func (o *owners) GrantMaintainer(_ context.Context, serviceID, userID string) error {
	o.granted = append(o.granted, serviceID+"/"+userID)
	return nil
}

type checks struct {
	asked   []authz.Resource
	actions []authz.Action
	deny    bool
}

func (c *checks) Can(_ context.Context, _ actor.Actor, action authz.Action, r authz.Resource) error {
	c.asked, c.actions = append(c.asked, r), append(c.actions, action)
	if c.deny {
		return apperror.Forbidden("no")
	}
	return nil
}

type published struct{ events []events.Event }

func (p *published) Publish(_ context.Context, e events.Event) { p.events = append(p.events, e) }

func withWorkflow(svc entities.Service) entities.Service {
	svc.BuildWorkflow = entities.DefaultBuildWorkflow
	return svc
}

var granted = &owners{}

func setup(existing ...entities.Service) (*store, *checks, *published, services.ServicesUsecase) {
	s, c, p := &store{bySlug: map[string]entities.Service{}}, &checks{}, &published{}
	for _, svc := range existing {
		s.bySlug[svc.Slug] = withWorkflow(svc)
	}
	granted = &owners{}
	return s, c, p, services.NewServicesUsecase(s, granted, c, p)
}

func Test_Create_MakesTheCreatorMaintainerAndPublishes(t *testing.T) {
	s, c, p, usecase := setup()

	svc, err := usecase.Create(ctx, ana, entities.NewService{Slug: "api", Name: " API "})

	require.NoError(t, err)
	require.Equal(t, svc.ID, s.bySlug["api"].ID)
	require.Equal(t, "API", svc.Name)
	require.Equal(t, authz.CreateService, c.actions[0])
	require.Equal(t, []string{svc.ID + "/ana"}, granted.granted)
	require.Equal(t, "service.created", p.events[0].Action)
	require.Equal(t, svc.ID, p.events[0].ServiceID)
}

func Test_Create_RejectsInvalidInputAndDenialWithoutGranting(t *testing.T) {
	_, _, _, usecase := setup()
	_, invalid := usecase.Create(ctx, ana, entities.NewService{Slug: "API", Name: "x"})
	_, c, _, denied := setup()
	c.deny = true
	_, forbidden := denied.Create(ctx, ana, entities.NewService{Slug: "api", Name: "x"})

	require.ErrorIs(t, invalid, apperror.Invalid(""))
	require.ErrorIs(t, forbidden, apperror.Forbidden(""))
	require.Empty(t, granted.granted)
}

func Test_Update_ValidatesTheResult(t *testing.T) {
	_, _, _, usecase := setup(entities.Service{ID: "s1", Slug: "api", Name: "API"})
	bad := "not a repo"

	_, err := usecase.Update(ctx, ana, "api", entities.ServiceChanges{GitHubRepo: &bad})

	require.ErrorIs(t, err, apperror.Invalid(""))
}
