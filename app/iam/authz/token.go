package authz

import (
	"context"
	"slices"

	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/adrianozp/kalzone/pkg/scope"
)

var scopeOf = map[Action][]scope.Scope{
	CreateService: {scope.Services}, EditService: {scope.Services}, EditQueue: {scope.Services}, EditDatabase: {scope.Services}, EditCron: {scope.Services},
	DeleteService: {scope.ServicesAdmin}, AdoptDatabase: {scope.ServicesAdmin}, ManageAccess: {scope.ServicesAdmin}, ManageInvites: {scope.ServicesAdmin},
	CreateRelease: {scope.Builds}, EditConfig: {scope.Config}, EditSecrets: {scope.Secrets}, Deploy: {scope.Deploy}, ReadLogs: {scope.Logs},
	ManageTokens: {scope.TokensAdmin},
	Rollback:     {scope.Deploy, scope.Remediate}, PauseQueue: {scope.Services, scope.Remediate},
	RestartWorkload: {scope.Deploy, scope.Remediate}, ResizeWorkload: {scope.Deploy, scope.Remediate},
	RecordIncident: {scope.Remediate},
}

func RemediationActions() []Action {
	var actions []Action
	for action, scopes := range scopeOf {
		if slices.Contains(scopes, scope.Remediate) {
			actions = append(actions, action)
		}
	}
	return actions
}

var protectable = map[Action]bool{EditConfig: true, EditSecrets: true, EditQueue: true, EditDatabase: true, EditCron: true, Deploy: true,
	Rollback: true, PauseQueue: true, RestartWorkload: true, ResizeWorkload: true,
}

var (
	errNeverForTokens   = apperror.Forbidden("no token can do this, sign in to the website")
	errApprovalRequired = apperror.New(apperror.CodeApprovalRequired, "changes to a protected environment need a human's approval").
				WithHint("use a bypass token, or ask a human to do it in the browser")
)

func (p Policy) tokenGate(ctx context.Context, a actor.Actor, action Action, r Resource) (Gate, error) {
	needed, allowed := scopeOf[action]
	if !allowed {
		return "", errNeverForTokens
	}
	if !hasAny(a.Token, needed) {
		return "", apperror.MissingScope(string(needed[0]))
	}
	if !protectable[action] {
		return Open, nil
	}
	return p.protectedRule(ctx, a, r)
}

func hasAny(t actor.Token, scopes []scope.Scope) bool {
	return slices.ContainsFunc(scopes, t.Has)
}

func (p Policy) protectedRule(ctx context.Context, a actor.Actor, r Resource) (Gate, error) {
	protected, err := p.environments.IsProtected(ctx, r.Environment)
	if err != nil {
		return "", err
	}
	if !protected {
		return Open, nil
	}
	if !a.Token.Has(scope.Protected) {
		return "", apperror.MissingScope(string(scope.Protected))
	}
	return protectedGate(a), nil
}

func protectedGate(a actor.Actor) Gate {
	switch {
	case a.Approved():
		return Approved
	case a.Token.Bypass:
		return Bypassed
	}
	return NeedsApproval
}

func PublishBypass(ctx context.Context, p Publisher, g Gate, a actor.Actor, action Action, r Resource) {
	if g == Bypassed {
		p.Publish(ctx, bypassEvent(a, action, r))
	}
}

func bypassEvent(a actor.Actor, action Action, r Resource) events.Event {
	return events.Event{
		ActorID: a.UserID, ActorLogin: a.Login, TokenID: a.Token.ID, TokenName: a.Token.Name,
		Action: "token.bypass_used", TargetKind: events.TargetToken, TargetID: a.Token.ID, TargetName: a.Token.Name,
		ServiceID: r.ServiceID, Environment: r.Environment, Details: map[string]any{"action": string(action)},
	}
}

func CanRead(a actor.Actor) error {
	if a.ViaToken() && !a.Token.Has(scope.Read) {
		return apperror.MissingScope(string(scope.Read))
	}
	return nil
}
