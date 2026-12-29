package actor

import (
	"slices"
	"time"

	"github.com/adrianozp/kalzone/pkg/scope"
)

type Token struct {
	ID         string
	Name       string
	Prefix     string
	Scopes     []scope.Scope
	ServiceIDs []string
	Bypass     bool
	ExpiresAt  time.Time
}

func (t Token) Has(s scope.Scope) bool {
	return slices.Contains(t.Scopes, s)
}

func (t Token) Reaches(serviceID string) bool {
	return len(t.ServiceIDs) == 0 || slices.Contains(t.ServiceIDs, serviceID)
}

type Approval struct {
	RequestID     string
	ApproverID    string
	ApproverLogin string
}

type Actor struct {
	UserID   string
	Login    string
	Admin    bool
	Services []string
	Token    Token
	Approval Approval
}

func (a Actor) SignedIn() bool {
	return a.UserID != ""
}

func (a Actor) ViaToken() bool {
	return a.Token.ID != ""
}

func (a Actor) Sees(serviceID string) bool {
	return a.Token.Reaches(serviceID) && (a.ownsAll() || slices.Contains(a.Services, serviceID))
}

func (a Actor) Unscoped() bool {
	return a.ownsAll() && len(a.Token.ServiceIDs) == 0
}

func (a Actor) ownsAll() bool {
	return !a.SignedIn() || a.Admin
}

func (a Actor) ServiceScope() ([]string, bool) {
	if len(a.Token.ServiceIDs) == 0 {
		return a.Services, a.Unscoped()
	}
	return slices.DeleteFunc(slices.Clone(a.Token.ServiceIDs), func(id string) bool { return !a.Sees(id) }), false
}

func (a Actor) Approved() bool {
	return a.Approval.RequestID != ""
}

func (a Actor) SessionAdmin() bool {
	return a.Admin && !a.ViaToken()
}
