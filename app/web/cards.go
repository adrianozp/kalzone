package web

import (
	"context"

	access "github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type EnvChip struct {
	Slug    string
	Release int
}

type ServiceRole struct {
	Service catalog.Service
	Role    authz.Role
}

func (v Views) envChips(ctx context.Context, serviceSlug string, envs []catalog.Environment) ([]EnvChip, error) {
	chips := make([]EnvChip, 0, len(envs))
	for _, env := range envs {
		live, _, err := v.live.Live(ctx, serviceSlug, env.Slug)
		if err != nil {
			return nil, err
		}
		chips = append(chips, EnvChip{Slug: env.Slug, Release: live.ReleaseNumber})
	}
	return chips, nil
}

func (v Views) RolesOf(ctx context.Context, a actor.Actor, userID string) ([]ServiceRole, error) {
	grants, err := v.grants.GrantsOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	byID, err := v.ServicesByID(ctx, serviceIDsOf(grants))
	if err != nil {
		return nil, err
	}
	roles := make([]ServiceRole, 0, len(grants))
	for _, g := range grants {
		if s, ok := byID[g.ServiceID]; ok && a.Sees(s.ID) {
			roles = append(roles, ServiceRole{Service: s, Role: g.Role})
		}
	}
	return roles, nil
}

func (v Views) MyRoles(ctx context.Context, userID string) (map[string]authz.Role, error) {
	grants, err := v.grants.GrantsOfUser(ctx, userID)
	roles := make(map[string]authz.Role, len(grants))
	for _, g := range grants {
		roles[g.ServiceID] = g.Role
	}
	return roles, err
}

func serviceIDsOf(grants []access.Grant) []string {
	ids := make([]string, 0, len(grants))
	for _, g := range grants {
		ids = append(ids, g.ServiceID)
	}
	return ids
}

func (v Views) LiveReleases(ctx context.Context, serviceSlug string, envs []catalog.Environment) ([]EnvChip, error) {
	return v.envChips(ctx, serviceSlug, envs)
}
