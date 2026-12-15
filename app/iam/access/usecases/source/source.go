package source

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
)

type GrantReader interface {
	Grant(ctx context.Context, serviceID, userID string) (entities.Grant, bool, error)
	GrantsOfUser(ctx context.Context, userID string) ([]entities.Grant, error)
	GrantsOn(ctx context.Context, serviceIDs []string) ([]entities.Grant, error)
}

type RoleSource struct {
	grants GrantReader
}

func NewRoleSource(grants GrantReader) RoleSource {
	return RoleSource{grants: grants}
}

func (s RoleSource) RoleOf(ctx context.Context, serviceID, userID string) (string, error) {
	g, found, err := s.grants.Grant(ctx, serviceID, userID)
	if err != nil || !found {
		return "", err
	}
	return string(g.Role), nil
}

func (s RoleSource) ServiceIDsOf(ctx context.Context, userID string) ([]string, error) {
	grants, err := s.grants.GrantsOfUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	ids := make([]string, 0, len(grants))
	for _, g := range grants {
		ids = append(ids, g.ServiceID)
	}
	return ids, nil
}

func (s RoleSource) UserIDsOn(ctx context.Context, serviceIDs []string) ([]string, error) {
	if len(serviceIDs) == 0 {
		return []string{}, nil
	}
	grants, err := s.grants.GrantsOn(ctx, serviceIDs)
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	ids := []string{}
	for _, g := range grants {
		if !seen[g.UserID] {
			seen[g.UserID], ids = true, append(ids, g.UserID)
		}
	}
	return ids, nil
}
