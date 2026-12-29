package tokens

import (
	"context"
	"slices"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/uuid"
)

var (
	errBypassNeedsAdmin = apperror.Forbidden("only a platform admin in a browser session can grant bypass")
	errServiceNotFound  = apperror.NotFound("service not found").WithHint("list services with GET /api/v1/services")
	errEscalation       = apperror.Forbidden("a token can only create tokens with its own scopes, or fewer")
)

func (u TokensUsecase) Create(ctx context.Context, a actor.Actor, d entities.TokenDraft) (entities.IssuedToken, error) {
	if err := u.authz.Can(ctx, a, authz.ManageTokens, authz.Resource{}); err != nil {
		return entities.IssuedToken{}, err
	}
	grant, err := u.grantFor(ctx, a, d)
	if err != nil {
		return entities.IssuedToken{}, err
	}
	issued, err := newIssued(a, grant)
	if err != nil {
		return entities.IssuedToken{}, err
	}
	return u.save(ctx, a, issued)
}

func (u TokensUsecase) grantFor(ctx context.Context, a actor.Actor, d entities.TokenDraft) (entities.TokenGrant, error) {
	grant, err := grantOf(d)
	if err != nil {
		return entities.TokenGrant{}, err
	}
	if grant.ServiceIDs, err = u.named(ctx, a, d.Services); err != nil {
		return entities.TokenGrant{}, err
	}
	return fitGrant(a, grant)
}

func (u TokensUsecase) named(ctx context.Context, a actor.Actor, slugs []string) ([]string, error) {
	if len(slugs) == 0 {
		return a.Token.ServiceIDs, nil
	}
	ids := make([]string, 0, len(slugs))
	for _, slug := range slugs {
		id, err := u.services.IDBySlug(ctx, slug)
		if err != nil {
			return nil, err
		}
		if !a.Sees(id) {
			return nil, errServiceNotFound
		}
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return slices.Compact(ids), nil
}

func (u TokensUsecase) save(ctx context.Context, a actor.Actor, issued entities.IssuedToken) (entities.IssuedToken, error) {
	if err := u.store.Create(ctx, issued.Token); err != nil {
		return entities.IssuedToken{}, err
	}
	u.publish(ctx, a, "token.created", issued.Token)
	return issued, nil
}

func grantOf(d entities.TokenDraft) (entities.TokenGrant, error) {
	scopes, err := d.Check()
	if err != nil {
		return entities.TokenGrant{}, err
	}
	expiresAt := d.ExpiresAt(clock.Now().UTC())
	return entities.TokenGrant{Name: d.Name, Scopes: scopes, Bypass: d.Bypass, ExpiresAt: expiresAt}, nil
}

func fitGrant(a actor.Actor, g entities.TokenGrant) (entities.TokenGrant, error) {
	if g.Bypass && !a.SessionAdmin() {
		return g, errBypassNeedsAdmin
	}
	if !a.ViaToken() {
		return g, nil
	}
	if !subset(g.Scopes, a.Token.Scopes) {
		return g, errEscalation
	}
	if g.ExpiresAt.After(a.Token.ExpiresAt) {
		g.ExpiresAt = a.Token.ExpiresAt
	}
	return g, nil
}

func subset[T comparable](inner, outer []T) bool {
	for _, item := range inner {
		if !slices.Contains(outer, item) {
			return false
		}
	}
	return true
}

func newIssued(a actor.Actor, g entities.TokenGrant) (entities.IssuedToken, error) {
	secret, err := entities.NewTokenSecret()
	if err != nil {
		return entities.IssuedToken{}, err
	}
	token := entities.AccessToken{
		ID: uuid.NewUUID(), OwnerID: a.UserID, Name: g.Name, Hash: secret.Hash, Prefix: secret.Prefix,
		Scopes: g.Scopes, ServiceIDs: g.ServiceIDs, Bypass: g.Bypass, CreatedAt: clock.Now().UTC(),
		CreatedByTokenID: a.Token.ID, ExpiresAt: g.ExpiresAt,
	}
	return entities.IssuedToken{Token: token, Secret: secret.Raw}, nil
}
