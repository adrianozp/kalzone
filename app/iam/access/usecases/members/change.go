package members

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/events"
)

type target struct {
	service entities.Service
	user    entities.UserRef
	current entities.Grant
	exists  bool
}

func (u MembersUsecase) Put(ctx context.Context, a actor.Actor, serviceSlug, login string, role authz.Role) (entities.Member, error) {
	if !role.Valid() {
		return entities.Member{}, errInvalidRole
	}
	t, err := u.resolve(ctx, a, serviceSlug, login)
	if err != nil {
		return entities.Member{}, err
	}
	if t.user.Disabled {
		return entities.Member{}, errRemovedPerson
	}
	if err := u.guardLastMaintainer(ctx, a, t, role); err != nil {
		return entities.Member{}, err
	}
	grant := entities.Grant{ServiceID: t.service.ID, UserID: t.user.ID, Role: role, CreatedAt: clock.Now().UTC()}
	if err := u.store.Put(ctx, grant); err != nil {
		return entities.Member{}, err
	}
	u.publisher.Publish(ctx, memberEvent(a, "service.member_put", t, string(role)))
	return entities.Member{User: t.user, Role: role, CreatedAt: grant.CreatedAt}, nil
}

func (u MembersUsecase) Remove(ctx context.Context, a actor.Actor, serviceSlug, login string) error {
	t, err := u.resolve(ctx, a, serviceSlug, login)
	if err != nil {
		return err
	}
	if !t.exists {
		return errNotAMember
	}
	if err := u.guardLastMaintainer(ctx, a, t, authz.RoleNone); err != nil {
		return err
	}
	if err := u.store.Delete(ctx, t.service.ID, t.user.ID); err != nil {
		return err
	}
	u.publisher.Publish(ctx, memberEvent(a, "service.member_removed", t, ""))
	return nil
}

func (u MembersUsecase) resolve(ctx context.Context, a actor.Actor, serviceSlug, login string) (target, error) {
	service, err := u.services.FindBySlug(ctx, serviceSlug)
	if err != nil {
		return target{}, err
	}
	if err := u.authz.Can(ctx, a, authz.ManageAccess, authz.Resource{ServiceID: service.ID}); err != nil {
		return target{}, err
	}
	user, err := u.users.FindByLogin(ctx, login)
	if err != nil {
		return target{}, err
	}
	current, exists, err := u.store.Grant(ctx, service.ID, user.ID)
	return target{service: service, user: user, current: current, exists: exists}, err
}

func (u MembersUsecase) guardLastMaintainer(ctx context.Context, a actor.Actor, t target, newRole authz.Role) error {
	losesMaintainer := t.exists && t.current.Role == authz.RoleMaintainer && newRole != authz.RoleMaintainer
	if a.SessionAdmin() || !losesMaintainer {
		return nil
	}
	count, err := u.store.CountMaintainers(ctx, t.service.ID)
	if err != nil {
		return err
	}
	if count <= 1 {
		return errLastMaintainer
	}
	return nil
}

func memberEvent(a actor.Actor, action string, t target, role string) events.Event {
	return events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name, Action: action,
		TargetKind: events.TargetService, TargetID: t.service.ID, TargetName: t.service.Slug, ServiceID: t.service.ID,
		Details: map[string]any{"login": t.user.Login, "role": role},
	}
}
