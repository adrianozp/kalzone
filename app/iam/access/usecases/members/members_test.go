package members_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/access/usecases/members"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

type store struct{ roles map[string]authz.Role }

func (s *store) Put(_ context.Context, g entities.Grant) error {
	s.roles[g.UserID] = g.Role
	return nil
}

func (s *store) Delete(_ context.Context, _, userID string) error {
	delete(s.roles, userID)
	return nil
}

func (s *store) Grant(_ context.Context, serviceID, userID string) (entities.Grant, bool, error) {
	role, ok := s.roles[userID]
	return entities.Grant{ServiceID: serviceID, UserID: userID, Role: role}, ok, nil
}

func (s *store) GrantsOfService(_ context.Context, serviceID string) ([]entities.Grant, error) {
	result := []entities.Grant{}
	for userID, role := range s.roles {
		result = append(result, entities.Grant{ServiceID: serviceID, UserID: userID, Role: role})
	}
	return result, nil
}

func (s *store) CountMaintainers(context.Context, string) (int64, error) {
	var count int64
	for _, role := range s.roles {
		if role == authz.RoleMaintainer {
			count++
		}
	}
	return count, nil
}

type services struct{}

func (services) FindBySlug(_ context.Context, slug string) (entities.Service, error) {
	if slug != "api" {
		return entities.Service{}, apperror.NotFound("service not found")
	}
	return entities.Service{ID: "s1", Slug: "api"}, nil
}

type users struct{}

func (users) FindByLogin(_ context.Context, login string) (entities.UserRef, error) {
	return entities.UserRef{ID: login, Login: login, Disabled: login == "gone"}, nil
}

func (users) FindByIDs(_ context.Context, ids []string) ([]entities.UserRef, error) {
	result := []entities.UserRef{}
	for _, id := range ids {
		result = append(result, entities.UserRef{ID: id, Login: id})
	}
	return result, nil
}

type allow struct{ err error }

func (a allow) Can(context.Context, actor.Actor, authz.Action, authz.Resource) error { return a.err }

type published struct{ events []events.Event }

func (p *published) Publish(_ context.Context, e events.Event) { p.events = append(p.events, e) }

var maintainer = actor.Actor{UserID: "mia", Login: "mia", Services: []string{"s1"}}
var admin = actor.Actor{UserID: "root", Login: "root", Admin: true}

func setup(roles map[string]authz.Role, err error) (*store, *published, members.MembersUsecase) {
	s, p := &store{roles: roles}, &published{}
	return s, p, members.NewMembersUsecase(s, services{}, users{}, allow{err}, p)
}

func Test_Put_AddsAMemberAndPublishes(t *testing.T) {
	s, p, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer}, nil)

	member, err := usecase.Put(ctx, maintainer, "api", "ana", authz.RoleDev)

	require.NoError(t, err)
	require.Equal(t, "ana", member.User.Login)
	require.Equal(t, authz.RoleDev, s.roles["ana"])
	require.Equal(t, "service.member_put", p.events[0].Action)
	require.Equal(t, "s1", p.events[0].ServiceID)
}

func Test_Put_RejectsUnknownRoleAndDeniedActor(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{}, nil)
	_, _, denied := setup(map[string]authz.Role{}, apperror.Forbidden("no"))

	_, roleErr := usecase.Put(ctx, maintainer, "api", "ana", authz.Role("owner"))
	_, deniedErr := denied.Put(ctx, maintainer, "api", "ana", authz.RoleDev)

	require.ErrorIs(t, roleErr, apperror.Invalid(""))
	require.ErrorIs(t, deniedErr, apperror.Forbidden(""))
}

func Test_TheLastMaintainerCannotBeDemotedOrRemovedByANonAdmin(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer, "ana": authz.RoleDev}, nil)
	lastMaintainer := apperror.New(apperror.CodeLastMaintainer, "")

	_, demoteErr := usecase.Put(ctx, maintainer, "api", "mia", authz.RoleDev)
	removeErr := usecase.Remove(ctx, maintainer, "api", "mia")

	require.ErrorIs(t, demoteErr, lastMaintainer)
	require.ErrorIs(t, removeErr, lastMaintainer)
}

func Test_AMaintainerCanStepDownWhenAnotherRemains(t *testing.T) {
	s, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer, "ana": authz.RoleMaintainer}, nil)

	_, err := usecase.Put(ctx, maintainer, "api", "mia", authz.RoleDev)

	require.NoError(t, err)
	require.Equal(t, authz.RoleDev, s.roles["mia"])
}

func Test_AnAdminCanRemoveTheLastMaintainer(t *testing.T) {
	s, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer}, nil)

	require.NoError(t, usecase.Remove(ctx, admin, "api", "mia"))

	require.Empty(t, s.roles)
}

func Test_Remove_SomeoneWhoIsNotAMemberIsNotFound(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{}, nil)

	err := usecase.Remove(ctx, maintainer, "api", "ghost")

	require.ErrorIs(t, err, apperror.NotFound(""))
}

func Test_List_ResolvesUsers(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer}, nil)

	list, err := usecase.List(ctx, maintainer, "api")

	require.NoError(t, err)
	require.Equal(t, "mia", list[0].User.Login)
	require.Equal(t, authz.RoleMaintainer, list[0].Role)
}

func Test_List_HidesAServiceFromSomeoneWithoutARole(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer}, nil)

	_, err := usecase.List(ctx, actor.Actor{UserID: "zed", Login: "zed"}, "api")

	require.ErrorIs(t, err, apperror.NotFound(""))
}

func Test_AnAdminsTokenCannotRemoveTheLastMaintainer(t *testing.T) {
	_, _, usecase := setup(map[string]authz.Role{"mia": authz.RoleMaintainer}, nil)
	adminToken := actor.Actor{UserID: "root", Login: "root", Admin: true, Token: actor.Token{ID: "tk1"}}

	err := usecase.Remove(ctx, adminToken, "api", "mia")

	require.ErrorIs(t, err, apperror.New(apperror.CodeLastMaintainer, ""))
}

func Test_Put_RefusesARemovedPerson(t *testing.T) {
	s, p, usecase := setup(map[string]authz.Role{}, nil)

	_, err := usecase.Put(ctx, admin, "api", "gone", authz.RoleDev)

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.EqualError(t, err, "this person was removed")
	require.Empty(t, s.roles)
	require.Empty(t, p.events)
}
