package authz_test

import (
	"context"
	"fmt"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

type roles map[string]string

func (r roles) RoleOf(_ context.Context, serviceID, userID string) (string, error) {
	return r[serviceID+"/"+userID], nil
}

type protection map[string]bool

func (p protection) IsProtected(_ context.Context, env string) (bool, error) {
	return p[env], nil
}

type recorder struct{ events []events.Event }

func (r *recorder) Publish(_ context.Context, e events.Event) { r.events = append(r.events, e) }

var policy = authz.NewPolicy(
	roles{"api/viewer": "viewer", "api/dev": "dev", "api/maintainer": "maintainer"},
	protection{"dev": false, "prod": true},
)

var people = map[string]actor.Actor{
	"anonymous":  {},
	"outsider":   {UserID: "outsider", Login: "outsider"},
	"viewer":     {UserID: "viewer", Login: "viewer"},
	"dev":        {UserID: "dev", Login: "dev"},
	"maintainer": {UserID: "maintainer", Login: "maintainer"},
	"admin":      {UserID: "admin", Login: "admin", Admin: true},
}

type rule struct {
	action  authz.Action
	env     string
	allowed []string
}

var matrix = []rule{
	{authz.CreateService, "", []string{"outsider", "viewer", "dev", "maintainer", "admin"}},
	{authz.ReadLogs, "", []string{"viewer", "dev", "maintainer", "admin"}},
	{authz.EditService, "", []string{"dev", "maintainer", "admin"}},
	{authz.CreateRelease, "", []string{"dev", "maintainer", "admin"}},
	{authz.EditConfig, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.EditConfig, "prod", []string{"maintainer", "admin"}},
	{authz.EditSecrets, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.EditSecrets, "prod", []string{"maintainer", "admin"}},
	{authz.EditQueue, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.EditQueue, "prod", []string{"maintainer", "admin"}},
	{authz.EditDatabase, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.EditDatabase, "prod", []string{"maintainer", "admin"}},
	{authz.EditCron, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.EditCron, "prod", []string{"maintainer", "admin"}},
	{authz.Deploy, "dev", []string{"dev", "maintainer", "admin"}},
	{authz.Deploy, "prod", []string{"maintainer", "admin"}},
	{authz.DeleteService, "", []string{"maintainer", "admin"}},
	{authz.ManageAccess, "", []string{"maintainer", "admin"}},
	{authz.ManageInvites, "", []string{"maintainer", "admin"}},
	{authz.ManagePeople, "", []string{"admin"}},
	{authz.ManageAdmins, "", []string{"admin"}},
	{authz.ApproveRequest, "", []string{"maintainer", "admin"}},
	{authz.AdoptDatabase, "dev", []string{"admin"}},
	{authz.AdoptDatabase, "prod", []string{"admin"}},
}

func Test_Policy_Matrix(t *testing.T) {
	for _, r := range matrix {
		for name, person := range people {
			t.Run(fmt.Sprintf("%s %s by %s", r.action, r.env, name), checkRule(r, name, person))
		}
	}
}

func checkRule(r rule, name string, person actor.Actor) func(t *testing.T) {
	return func(t *testing.T) {
		err := policy.Can(context.Background(), person, r.action, authz.Resource{ServiceID: "api", Environment: r.env})
		assertDecision(t, name, contains(r.allowed, name), err)
	}
}

func Test_Policy_RolesOnAnotherServiceDoNotCount(t *testing.T) {
	err := policy.Can(context.Background(), people["maintainer"], authz.EditService, authz.Resource{ServiceID: "web"})

	require.ErrorIs(t, err, apperror.Forbidden(""))
}

func Test_Policy_InvitesWithoutAServiceAreForAdmins(t *testing.T) {
	maintainer := policy.Can(context.Background(), people["maintainer"], authz.ManageInvites, authz.Resource{})
	admin := policy.Can(context.Background(), people["admin"], authz.ManageInvites, authz.Resource{})

	require.ErrorIs(t, maintainer, apperror.Forbidden(""))
	require.NoError(t, admin)
}

func Test_Policy_UnknownActionIsForbidden(t *testing.T) {
	err := policy.Can(context.Background(), people["maintainer"], authz.Action("nope"), authz.Resource{ServiceID: "api"})

	require.ErrorIs(t, err, apperror.Forbidden(""))
}

func assertDecision(t *testing.T, name string, allowed bool, err error) {
	t.Helper()
	switch {
	case allowed:
		require.NoError(t, err)
	case name == "anonymous":
		require.ErrorIs(t, err, apperror.New(apperror.CodeUnauthenticated, ""))
	default:
		require.ErrorIs(t, err, apperror.Forbidden(""))
	}
}

func contains(list []string, item string) bool {
	for _, candidate := range list {
		if candidate == item {
			return true
		}
	}
	return false
}
