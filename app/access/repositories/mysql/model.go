package mysql

import (
	"time"

	"github.com/klzn-labs/kalzone/app/access/entities"
	"github.com/klzn-labs/kalzone/app/authz"
)

type serviceRole struct {
	ServiceID string `gorm:"primaryKey"`
	UserID    string `gorm:"primaryKey"`
	Role      string
	CreatedAt time.Time
}

func (serviceRole) TableName() string { return "service_roles" }

func (r serviceRole) toEntity() entities.Grant {
	return entities.Grant{ServiceID: r.ServiceID, UserID: r.UserID, Role: authz.Role(r.Role), CreatedAt: r.CreatedAt}
}
