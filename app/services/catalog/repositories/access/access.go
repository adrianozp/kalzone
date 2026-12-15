package access

import (
	"context"

	access "github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/pkg/clock"
)

type RolePutter interface {
	Put(ctx context.Context, g access.Grant) error
}

type Owners struct {
	roles RolePutter
}

func NewOwners(roles RolePutter) Owners {
	return Owners{roles: roles}
}

func (o Owners) GrantMaintainer(ctx context.Context, serviceID, userID string) error {
	return o.roles.Put(ctx, access.Grant{ServiceID: serviceID, UserID: userID, Role: authz.RoleMaintainer, CreatedAt: clock.Now().UTC()})
}
