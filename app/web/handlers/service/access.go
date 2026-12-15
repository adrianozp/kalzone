package service

import (
	"context"

	access "github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/accounts"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/gin-gonic/gin"
)

type Members interface {
	List(ctx context.Context, a actor.Actor, serviceSlug string) ([]access.Member, error)
	Put(ctx context.Context, a actor.Actor, serviceSlug, login string, role authz.Role) (access.Member, error)
	Remove(ctx context.Context, a actor.Actor, serviceSlug, login string) error
}

type Users interface {
	ListFor(ctx context.Context, a actor.Actor) ([]identity.User, error)
}

type Invites interface {
	Create(ctx context.Context, a actor.Actor, serviceSlug, role string) (accounts.Invite, error)
	List(ctx context.Context, a actor.Actor, serviceSlug string) ([]identity.AccountLink, error)
	Revoke(ctx context.Context, a actor.Actor, serviceSlug, id string) error
}

type Access struct {
	Members    []access.Member
	People     []identity.User
	CanManage  bool
	Passwords  bool
	CanInvite  bool
	Invites    []identity.AccountLink
	InviteURL  string
	InviteRole string
}

func (h ServiceHandler) access(ctx context.Context, a actor.Actor, service catalog.Service) (Access, error) {
	members, err := h.members.List(ctx, a, service.Slug)
	if err != nil {
		return Access{}, err
	}
	resource := authz.Resource{ServiceID: service.ID}
	result := Access{Members: members, Passwords: h.passwords, CanManage: h.views.Can(ctx, a, authz.ManageAccess, resource)}
	if result.People, err = h.people(ctx, a, result.CanManage); err != nil {
		return Access{}, err
	}
	return h.withInvites(ctx, a, service, result)
}

func (h ServiceHandler) people(ctx context.Context, a actor.Actor, canManage bool) ([]identity.User, error) {
	if !canManage {
		return nil, nil
	}
	return h.users.ListFor(ctx, a)
}

func (h ServiceHandler) withInvites(ctx context.Context, a actor.Actor, service catalog.Service, result Access) (Access, error) {
	if !h.passwords || !h.views.Can(ctx, a, authz.ManageInvites, authz.Resource{ServiceID: service.ID}) {
		return result, nil
	}
	invites, err := h.invites.List(ctx, a, service.Slug)
	result.CanInvite, result.Invites = true, invites
	return result, err
}

func (h ServiceHandler) PutMember(c *gin.Context) {
	login, role := c.PostForm("login"), c.PostForm("role")
	_, err := h.members.Put(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), login, authz.Role(role))
	h.finish(c, err, "@"+login+" is now "+role)
}

func (h ServiceHandler) RemoveMember(c *gin.Context) {
	login := c.Param("login")
	err := h.members.Remove(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), login)
	h.finish(c, err, "@"+login+" removed")
}

func (h ServiceHandler) CreateInvite(c *gin.Context) {
	invite, err := h.invites.Create(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.PostForm("role"))
	if err != nil {
		web.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	h.show(c, func(d *data) { d.Access.InviteURL, d.Access.InviteRole = invite.URL, invite.Link.Role })
}

func (h ServiceHandler) RevokeInvite(c *gin.Context) {
	err := h.invites.Revoke(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("id"))
	h.finish(c, err, "Invite revoked")
}

func (h ServiceHandler) finish(c *gin.Context, err error, message string) {
	if err != nil {
		web.Fail(c, err)
		return
	}
	web.Done(c, "/services/"+c.Param("service"), message)
}
