package services

import (
	"context"
	"strings"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/uuid"
)

func (u ServicesUsecase) Create(ctx context.Context, a actor.Actor, n entities.NewService) (entities.Service, error) {
	if err := u.authz.Can(ctx, a, authz.CreateService, authz.Resource{}); err != nil {
		return entities.Service{}, err
	}
	s := newService(n)
	if err := s.Validate(); err != nil {
		return entities.Service{}, err
	}
	if err := u.store.Create(ctx, s); err != nil {
		return entities.Service{}, err
	}
	if err := u.owners.GrantMaintainer(ctx, s.ID, a.UserID); err != nil {
		return entities.Service{}, err
	}
	u.publisher.Publish(ctx, serviceEvent(a, "service.created", s, map[string]any{"name": s.Name}))
	return s, nil
}

func newService(n entities.NewService) entities.Service {
	return entities.Service{
		ID: uuid.NewUUID(), Slug: n.Slug, Name: strings.TrimSpace(n.Name), Description: strings.TrimSpace(n.Description),
		GitHubRepo: strings.TrimSpace(n.GitHubRepo), ImageRepository: strings.TrimSpace(n.ImageRepository),
		BuildWorkflow: entities.DefaultBuildWorkflow, Status: entities.StatusActive, CreatedAt: clock.Now().UTC(),
	}
}

func (u ServicesUsecase) Update(ctx context.Context, a actor.Actor, slug string, c entities.ServiceChanges) (entities.Service, error) {
	s, err := u.changeable(ctx, a, slug, authz.EditService)
	if err != nil {
		return entities.Service{}, err
	}
	updated := c.ApplyTo(s)
	if err := updated.Validate(); err != nil {
		return entities.Service{}, err
	}
	if err := u.store.Update(ctx, updated); err != nil {
		return entities.Service{}, err
	}
	u.publisher.Publish(ctx, serviceEvent(a, "service.updated", updated, map[string]any{"name": updated.Name}))
	return updated, nil
}

func (u ServicesUsecase) MarkDecommissioning(ctx context.Context, a actor.Actor, slug string) (entities.Service, error) {
	s, err := u.authorized(ctx, a, slug, authz.DeleteService)
	if err != nil || s.Decommissioning() {
		return s, err
	}
	s.Status = entities.StatusDecommissioning
	if err := u.store.Update(ctx, s); err != nil {
		return entities.Service{}, err
	}
	u.publisher.Publish(ctx, serviceEvent(a, "service.decommissioning", s, nil))
	return s, nil
}

func (u ServicesUsecase) MarkDeleted(ctx context.Context, a actor.Actor, id string) error {
	s, err := u.store.FindByID(ctx, id)
	if err != nil {
		return err
	}
	now := clock.Now().UTC()
	s.DeletedAt = &now
	if err := u.store.Update(ctx, s); err != nil {
		return err
	}
	u.publisher.Publish(ctx, serviceEvent(a, "service.deleted", s, nil))
	return nil
}

var errDecommissioning = apperror.Conflict("this service is being deleted").WithHint("it cannot change until the teardown finishes")

func (u ServicesUsecase) changeable(ctx context.Context, a actor.Actor, slug string, action authz.Action) (entities.Service, error) {
	s, err := u.authorized(ctx, a, slug, action)
	if err == nil && s.Decommissioning() {
		return entities.Service{}, errDecommissioning
	}
	return s, err
}

func (u ServicesUsecase) authorized(ctx context.Context, a actor.Actor, slug string, action authz.Action) (entities.Service, error) {
	s, err := u.store.FindBySlug(ctx, slug)
	if err != nil {
		return entities.Service{}, err
	}
	return s, u.authz.Can(ctx, a, action, authz.Resource{ServiceID: s.ID})
}
