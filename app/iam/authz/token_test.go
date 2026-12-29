package authz_test

import (
	"context"
	"errors"
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/stretchr/testify/require"
)

func via(owner string, scopes []scope.Scope, bypass bool) actor.Actor {
	a := people[owner]
	a.Token = actor.Token{ID: "tok", Name: "claude-local", Scopes: scopes, Bypass: bypass}
	return a
}

func only(s ...scope.Scope) []scope.Scope { return s }

type tokenCase struct {
	name   string
	actor  actor.Actor
	action authz.Action
	env    string
	code   apperror.Code
}

var tokenCases = []tokenCase{
	{"a dev's deploy token deploys dev", via("dev", only(scope.Deploy), false), authz.Deploy, "dev", ""},
	{"a missing scope is named", via("dev", only(scope.Read), false), authz.Deploy, "dev", apperror.CodeMissingScope},
	{"the owner lacks the role", via("outsider", scope.All, true), authz.Deploy, "dev", apperror.CodeForbidden},
	{"a dev owner never reaches prod", via("dev", scope.All, true), authz.Deploy, "prod", apperror.CodeForbidden},
	{"prod without protected", via("maintainer", only(scope.Deploy), false), authz.Deploy, "prod", apperror.CodeMissingScope},
	{"prod without bypass", via("maintainer", only(scope.Deploy, scope.Protected), false), authz.Deploy, "prod", apperror.CodeApprovalRequired},
	{"prod with bypass", via("maintainer", only(scope.Deploy, scope.Protected), true), authz.Deploy, "prod", ""},
	{"config on prod needs approval too", via("maintainer", only(scope.Config, scope.Protected), false), authz.EditConfig, "prod", apperror.CodeApprovalRequired},
	{"secrets need their own scope", via("dev", only(scope.Config), false), authz.EditSecrets, "dev", apperror.CodeMissingScope},
	{"secrets with the secrets scope", via("dev", only(scope.Secrets), false), authz.EditSecrets, "dev", ""},
	{"queues go with services", via("dev", only(scope.Services), false), authz.EditQueue, "dev", ""},
	{"databases go with services", via("dev", only(scope.Services), false), authz.EditDatabase, "dev", ""},
	{"databases on prod need approval", via("maintainer", only(scope.Services, scope.Protected), false), authz.EditDatabase, "prod", apperror.CodeApprovalRequired},
	{"crons go with services", via("dev", only(scope.Services), false), authz.EditCron, "dev", ""},
	{"crons on prod need approval", via("maintainer", only(scope.Services, scope.Protected), false), authz.EditCron, "prod", apperror.CodeApprovalRequired},
	{"deleting needs services:admin", via("maintainer", only(scope.Services), false), authz.DeleteService, "", apperror.CodeMissingScope},
	{"adopting needs services:admin", via("admin", only(scope.Services), false), authz.AdoptDatabase, "prod", apperror.CodeMissingScope},
	{"an admin's token adopts prod with services:admin alone", via("admin", only(scope.ServicesAdmin), false), authz.AdoptDatabase, "prod", ""},
	{"a maintainer's token never adopts", via("maintainer", scope.All, true), authz.AdoptDatabase, "prod", apperror.CodeForbidden},
	{"builds", via("dev", only(scope.Builds), false), authz.CreateRelease, "", ""},
	{"an admin owner is bound by scopes", via("admin", only(scope.Read), false), authz.EditService, "", apperror.CodeMissingScope},
	{"a maintainer's token invites with services:admin", via("maintainer", only(scope.ServicesAdmin), false), authz.ManageInvites, "", ""},
	{"invites need services:admin", via("maintainer", only(scope.Services), false), authz.ManageInvites, "", apperror.CodeMissingScope},
	{"people.manage is never for tokens", via("admin", scope.All, true), authz.ManagePeople, "", apperror.CodeForbidden},
	{"admins.manage is never for tokens", via("admin", scope.All, true), authz.ManageAdmins, "", apperror.CodeForbidden},
	{"tokens.manage needs tokens:admin", via("outsider", only(scope.Read), false), authz.ManageTokens, "", apperror.CodeMissingScope},
	{"tokens.manage with tokens:admin", via("outsider", only(scope.TokensAdmin), false), authz.ManageTokens, "", ""},
}

func Test_Policy_Tokens(t *testing.T) {
	for _, c := range tokenCases {
		t.Run(c.name, checkToken(c))
	}
}

func checkToken(c tokenCase) func(t *testing.T) {
	return func(t *testing.T) {
		err := policy.Can(context.Background(), c.actor, c.action, authz.Resource{ServiceID: "api", Environment: c.env})
		requireCode(t, c.code, err)
	}
}

func requireCode(t *testing.T, code apperror.Code, err error) {
	t.Helper()
	if code == "" {
		require.NoError(t, err)
		return
	}
	require.Equal(t, code, apperror.CodeOf(err), "%v", err)
}

func Test_Policy_SessionsManageTheirOwnTokens(t *testing.T) {
	err := policy.Can(context.Background(), people["outsider"], authz.ManageTokens, authz.Resource{})

	require.NoError(t, err)
}

func Test_Policy_ErrorsSayWhatIsMissing(t *testing.T) {
	ctx := context.Background()
	scopeErr := policy.Can(ctx, via("dev", only(scope.Read), false), authz.Deploy, authz.Resource{ServiceID: "api", Environment: "dev"})

	require.Equal(t, "deploy", asAppError(t, scopeErr).RequiredScope)
	require.Equal(t, "this token lacks deploy", scopeErr.Error())
}

func asAppError(t *testing.T, err error) *apperror.AppError {
	t.Helper()
	appErr, ok := err.(*apperror.AppError)
	require.True(t, ok, "%T", err)
	return appErr
}

func approvedBy(a actor.Actor, requestID string) actor.Actor {
	a.Approval = actor.Approval{RequestID: requestID, ApproverID: "maintainer", ApproverLogin: "maintainer"}
	return a
}

func Test_Policy_GateSaysHowAProtectedChangeMayRun(t *testing.T) {
	ctx := context.Background()
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}
	asking := via("maintainer", only(scope.Deploy, scope.Protected), false)

	needs, needsErr := policy.Gate(ctx, asking, authz.Deploy, prod)
	bypassed, _ := policy.Gate(ctx, via("maintainer", only(scope.Deploy, scope.Protected), true), authz.Deploy, prod)
	approved, _ := policy.Gate(ctx, approvedBy(asking, "c1"), authz.Deploy, prod)
	dev, _ := policy.Gate(ctx, asking, authz.Deploy, authz.Resource{ServiceID: "api", Environment: "dev"})
	session, _ := policy.Gate(ctx, people["maintainer"], authz.Deploy, prod)

	require.NoError(t, needsErr)
	require.Equal(t, authz.NeedsApproval, needs)
	require.Equal(t, authz.Bypassed, bypassed)
	require.Equal(t, authz.Approved, approved)
	require.Equal(t, authz.Open, dev)
	require.Equal(t, authz.Open, session)
}

func Test_Policy_AnApprovalDoesNotReplaceTheProtectedScope(t *testing.T) {
	a := approvedBy(via("maintainer", only(scope.Deploy), false), "c1")

	_, err := policy.Gate(context.Background(), a, authz.Deploy, authz.Resource{ServiceID: "api", Environment: "prod"})

	requireCode(t, apperror.CodeMissingScope, err)
}

func Test_Policy_AnApprovalDoesNotReplaceTheOwnersRole(t *testing.T) {
	a := approvedBy(via("dev", only(scope.Deploy, scope.Protected), false), "c1")

	_, err := policy.Gate(context.Background(), a, authz.Deploy, authz.Resource{ServiceID: "api", Environment: "prod"})

	requireCode(t, apperror.CodeForbidden, err)
}

func Test_Policy_OnlyABrowserSessionApproves(t *testing.T) {
	ctx := context.Background()
	api := authz.Resource{ServiceID: "api"}

	viaToken := policy.Can(ctx, via("maintainer", scope.All, true), authz.ApproveRequest, api)
	dev := policy.Can(ctx, people["dev"], authz.ApproveRequest, api)

	requireCode(t, apperror.CodeForbidden, viaToken)
	requireCode(t, apperror.CodeForbidden, dev)
	require.NoError(t, policy.Can(ctx, people["maintainer"], authz.ApproveRequest, api))
}

func Test_PublishBypass_OnlyWhenTheGateWasBypassed(t *testing.T) {
	rec := &recorder{}
	a := via("maintainer", only(scope.Deploy, scope.Protected), true)
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}

	authz.PublishBypass(context.Background(), rec, authz.Open, a, authz.Deploy, prod)
	authz.PublishBypass(context.Background(), rec, authz.Approved, a, authz.Deploy, prod)
	authz.PublishBypass(context.Background(), rec, authz.Bypassed, a, authz.Deploy, prod)

	require.Len(t, rec.events, 1)
	require.Equal(t, "token.bypass_used", rec.events[0].Action)
	require.Equal(t, "tok", rec.events[0].TokenID)
	require.Equal(t, "prod", rec.events[0].Environment)
	require.Equal(t, "deploy", rec.events[0].Details["action"])
}

func Test_CanRead_NeedsTheReadScopeOnlyFromAToken(t *testing.T) {
	require.NoError(t, authz.CanRead(people["dev"]))
	require.NoError(t, authz.CanRead(via("dev", only(scope.Read), false)))
	requireCode(t, apperror.CodeMissingScope, authz.CanRead(via("dev", only(scope.Deploy), false)))
	requireCode(t, apperror.CodeMissingScope, authz.CanRead(via("dev", only(scope.Logs), false)))
}

type brokenProtection struct{}

func (brokenProtection) IsProtected(context.Context, string) (bool, error) {
	return false, errors.New("protection lookup failed")
}

func Test_Policy_AFailedProtectionLookupIsAnErrorNotOpen(t *testing.T) {
	broken := authz.NewPolicy(roles{}, brokenProtection{})

	gate, err := broken.Gate(context.Background(), via("admin", scope.All, false), authz.EditConfig, authz.Resource{ServiceID: "api", Environment: "prod"})

	require.Error(t, err)
	require.NotEqual(t, authz.Open, gate)
}

var remediations = []authz.Action{authz.Rollback, authz.PauseQueue, authz.RestartWorkload, authz.ResizeWorkload}

func Test_TokenGate_RemediateAllowsRollbackPauseRestartResize(t *testing.T) {
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}
	a := via("maintainer", only(scope.Remediate, scope.Protected), true)

	for _, action := range remediations {
		gate, err := policy.Gate(context.Background(), a, action, prod)

		require.NoError(t, err, action)
		require.Equal(t, authz.Bypassed, gate, action)
	}
}

func Test_TokenGate_RemediateRefusesDeployConfigSecretsServices(t *testing.T) {
	dev := authz.Resource{ServiceID: "api", Environment: "dev"}
	a := via("dev", only(scope.Remediate), true)

	for _, action := range []authz.Action{authz.Deploy, authz.EditConfig, authz.EditSecrets, authz.CreateService, authz.EditQueue} {
		err := policy.Can(context.Background(), a, action, dev)

		requireCode(t, apperror.CodeMissingScope, err)
	}
}

func Test_TokenGate_DeployScopeStillRollsBack(t *testing.T) {
	a := via("maintainer", only(scope.Deploy, scope.Protected), false)

	gate, err := policy.Gate(context.Background(), a, authz.Rollback, authz.Resource{ServiceID: "api", Environment: "prod"})

	require.NoError(t, err)
	require.Equal(t, authz.NeedsApproval, gate)
}

func Test_TokenGate_RemediationNeedsTheProtectedScopeOnProd(t *testing.T) {
	a := via("maintainer", only(scope.Remediate), true)

	err := policy.Can(context.Background(), a, authz.Rollback, authz.Resource{ServiceID: "api", Environment: "prod"})

	require.Equal(t, "protected", asAppError(t, err).RequiredScope)
}

func Test_Policy_RemediationFollowsTheDeployRoleRule(t *testing.T) {
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}

	for _, action := range remediations {
		require.NoError(t, policy.Can(context.Background(), people["maintainer"], action, prod), action)
		requireCode(t, apperror.CodeForbidden, policy.Can(context.Background(), people["dev"], action, prod))
	}
}

func Test_TokenGate_RecordIncidentNeedsRemediateAndIsNeverGated(t *testing.T) {
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}
	healer := via("maintainer", only(scope.Remediate), false)
	deployer := via("maintainer", only(scope.Deploy, scope.Services, scope.Read), false)

	gate, err := policy.Gate(context.Background(), healer, authz.RecordIncident, prod)
	refused := policy.Can(context.Background(), deployer, authz.RecordIncident, prod)

	require.NoError(t, err)
	require.Equal(t, authz.Open, gate)
	require.Equal(t, "remediate", asAppError(t, refused).RequiredScope)
}

func Test_Policy_RecordIncidentFollowsTheDeployRoleRule(t *testing.T) {
	prod := authz.Resource{ServiceID: "api", Environment: "prod"}
	dev := authz.Resource{ServiceID: "api", Environment: "dev"}

	require.NoError(t, policy.Can(context.Background(), people["maintainer"], authz.RecordIncident, prod))
	require.NoError(t, policy.Can(context.Background(), people["dev"], authz.RecordIncident, dev))
	requireCode(t, apperror.CodeForbidden, policy.Can(context.Background(), people["dev"], authz.RecordIncident, prod))
}

func naming(a actor.Actor, serviceIDs ...string) actor.Actor {
	a.Token.ServiceIDs = serviceIDs
	return a
}

var namedCases = []struct {
	name   string
	actor  actor.Actor
	action authz.Action
	on     authz.Resource
	code   apperror.Code
}{
	{"a named service", naming(via("admin", scope.All, true), "api"), authz.Deploy, authz.Resource{ServiceID: "api", Environment: "prod"}, ""},
	{"an admin's other service", naming(via("admin", scope.All, true), "web"), authz.RestartWorkload, authz.Resource{ServiceID: "api", Environment: "prod"}, apperror.CodeForbidden},
	{"a maintainer's other service", naming(via("maintainer", scope.All, true), "web"), authz.ResizeWorkload, authz.Resource{ServiceID: "api", Environment: "dev"}, apperror.CodeForbidden},
	{"naming never adds a role", naming(via("outsider", scope.All, true), "api"), authz.Deploy, authz.Resource{ServiceID: "api", Environment: "dev"}, apperror.CodeForbidden},
	{"creating a service", naming(via("admin", scope.All, true), "api"), authz.CreateService, authz.Resource{}, apperror.CodeForbidden},
	{"what belongs to no service", naming(via("admin", scope.All, true), "api"), authz.EditDatabase, authz.Resource{Environment: "dev"}, apperror.CodeForbidden},
	{"its owner's tokens", naming(via("admin", scope.All, true), "api"), authz.ManageTokens, authz.Resource{}, ""},
}

func Test_Policy_ATokenActsOnlyOnTheServicesItNames(t *testing.T) {
	for _, c := range namedCases {
		t.Run(c.name, func(t *testing.T) {
			requireCode(t, c.code, policy.Can(context.Background(), c.actor, c.action, c.on))
		})
	}
}
