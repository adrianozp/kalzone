package access

import (
	"context"

	access "github.com/klzn-labs/kalzone/app/access/entities"
	"github.com/klzn-labs/kalzone/app/authz"
	"github.com/klzn-labs/kalzone/pkg/clock"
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
