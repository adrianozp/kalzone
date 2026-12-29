package authz

import (
	"context"

	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/events"
)

type Action string

const (
	CreateService   Action = "service.create"
	EditService     Action = "service.edit"
	DeleteService   Action = "service.delete"
	EditConfig      Action = "config.edit"
	EditSecrets     Action = "secrets.edit"
	EditQueue       Action = "queue.edit"
	EditDatabase    Action = "database.edit"
	EditCron        Action = "cron.edit"
	AdoptDatabase   Action = "database.adopt"
	CreateRelease   Action = "release.create"
	Deploy          Action = "deploy"
	Rollback        Action = "deploy.rollback"
	PauseQueue      Action = "queue.pause"
	RestartWorkload Action = "runtime.restart"
	ResizeWorkload  Action = "runtime.resize"
	ManageAccess    Action = "service.access"
	ManageInvites   Action = "invites.manage"
	ManagePeople    Action = "people.manage"
	RecordIncident  Action = "incident.record"
	ManageAdmins    Action = "admins.manage"
	ManageTokens    Action = "tokens.manage"
	ApproveRequest  Action = "request.approve"
	ReadLogs        Action = "logs.read"
)

type Gate string

const (
	Open          Gate = "open"
	Bypassed      Gate = "bypassed"
	Approved      Gate = "approved"
	NeedsApproval Gate = "needs_approval"
)

type Role string

const (
	RoleNone       Role = ""
	RoleViewer     Role = "viewer"
	RoleDev        Role = "dev"
	RoleMaintainer Role = "maintainer"
)

var rank = map[Role]int{RoleViewer: 1, RoleDev: 2, RoleMaintainer: 3}

func (r Role) Valid() bool {
	return rank[r] > 0
}

func (r Role) AtLeast(required Role) bool {
	return r.Valid() && rank[r] >= rank[required]
}

type Resource struct {
	ServiceID   string
	Environment string
}

type RoleReader interface {
	RoleOf(ctx context.Context, serviceID, userID string) (string, error)
}

type ProtectionReader interface {
	IsProtected(ctx context.Context, environment string) (bool, error)
}

var (
	errUnauthenticated = apperror.New(apperror.CodeUnauthenticated, "sign in first")
	errForbidden       = apperror.Forbidden("you are not allowed to do this")
	errOutsideToken    = apperror.Forbidden("this token acts only on the services it names")
)

type Publisher interface {
	Publish(ctx context.Context, event events.Event)
}

type Policy struct {
	roles        RoleReader
	environments ProtectionReader
}

func NewPolicy(roles RoleReader, environments ProtectionReader) Policy {
	return Policy{roles: roles, environments: environments}
}

func (p Policy) Can(ctx context.Context, a actor.Actor, action Action, r Resource) error {
	_, err := Direct(p.Gate(ctx, a, action, r))
	return err
}

func (p Policy) Gate(ctx context.Context, a actor.Actor, action Action, r Resource) (Gate, error) {
	if !a.SignedIn() {
		return "", errUnauthenticated
	}
	if action != ManageTokens && !a.Token.Reaches(r.ServiceID) {
		return "", errOutsideToken
	}
	if err := p.ownerCan(ctx, a, action, r); err != nil {
		return "", err
	}
	if !a.ViaToken() {
		return Open, nil
	}
	return p.tokenGate(ctx, a, action, r)
}

func Direct(g Gate, err error) (Gate, error) {
	if err == nil && g == NeedsApproval {
		return "", errApprovalRequired
	}
	return g, err
}

func (p Policy) ownerCan(ctx context.Context, a actor.Actor, action Action, r Resource) error {
	if a.Admin || action == ManageTokens || action == CreateService {
		return nil
	}
	required, err := p.requiredRole(ctx, action, r)
	if err != nil || required == RoleNone {
		return firstOr(err, errForbidden)
	}
	return p.requireRole(ctx, a, r.ServiceID, required)
}

func (p Policy) requiredRole(ctx context.Context, action Action, r Resource) (Role, error) {
	switch action {
	case ReadLogs:
		return RoleViewer, nil
	case EditService, CreateRelease:
		return RoleDev, nil
	case DeleteService, ManageAccess, ManageInvites, ApproveRequest:
		return RoleMaintainer, nil
	case EditConfig, EditSecrets, EditQueue, EditDatabase, EditCron, Deploy, Rollback, PauseQueue, RestartWorkload, ResizeWorkload, RecordIncident:
		return p.roleForEnvironment(ctx, r.Environment)
	}
	return RoleNone, nil
}

func (p Policy) roleForEnvironment(ctx context.Context, environment string) (Role, error) {
	protected, err := p.environments.IsProtected(ctx, environment)
	if err != nil {
		return RoleNone, err
	}
	if protected {
		return RoleMaintainer, nil
	}
	return RoleDev, nil
}

func (p Policy) requireRole(ctx context.Context, a actor.Actor, serviceID string, required Role) error {
	if serviceID == "" {
		return errForbidden
	}
	role, err := p.roles.RoleOf(ctx, serviceID, a.UserID)
	if err != nil {
		return err
	}
	if Role(role).AtLeast(required) {
		return nil
	}
	return errForbidden
}

func firstOr(err, fallback error) error {
	if err != nil {
		return err
	}
	return fallback
}
