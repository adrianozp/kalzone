package entities

import (
	"time"

	"github.com/klzn-labs/kalzone/app/authz"
)

type Grant struct {
	ServiceID string
	UserID    string
	Role      authz.Role
	CreatedAt time.Time
}

type Service struct {
	ID   string
	Slug string
}

type UserRef struct {
	ID        string
	Login     string
	Name      string
	AvatarURL string
	Disabled  bool
}

type Member struct {
	User      UserRef
	Role      authz.Role
	CreatedAt time.Time
}
