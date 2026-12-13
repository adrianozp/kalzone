package actor

import (
	"slices"
	"time"

	"github.com/klzn-labs/kalzone/pkg/scope"
)

type Token struct {
	ID        string
	Name      string
	Prefix    string
	Scopes    []scope.Scope
	Bypass    bool
	ExpiresAt time.Time
}

func (t Token) Has(s scope.Scope) bool {
	return slices.Contains(t.Scopes, s)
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
	return a.Unscoped() || slices.Contains(a.Services, serviceID)
}

func (a Actor) Unscoped() bool {
	return !a.SignedIn() || a.Admin
}

func (a Actor) ServiceScope() ([]string, bool) {
	return a.Services, a.Unscoped()
}

func (a Actor) Approved() bool {
	return a.Approval.RequestID != ""
}

func (a Actor) SessionAdmin() bool {
	return a.Admin && !a.ViaToken()
}
