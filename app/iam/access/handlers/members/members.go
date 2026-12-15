package members

import (
	"context"
	"net/http"
	"time"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type Members interface {
	List(ctx context.Context, a actor.Actor, serviceSlug string) ([]entities.Member, error)
	Put(ctx context.Context, a actor.Actor, serviceSlug, login string, role authz.Role) (entities.Member, error)
	Remove(ctx context.Context, a actor.Actor, serviceSlug, login string) error
}

type MembersHandler struct {
	members Members
}

func NewMembersHandler(members Members) MembersHandler {
	return MembersHandler{members: members}
}

type memberDTO struct {
	Login     string    `json:"login"`
	Name      string    `json:"name"`
	AvatarURL string    `json:"avatar_url"`
	Role      string    `json:"role" enum:"viewer,dev,maintainer"`
	Since     time.Time `json:"since"`
}

func toDTO(m entities.Member) memberDTO {
	return memberDTO{Login: m.User.Login, Name: m.User.Name, AvatarURL: m.User.AvatarURL, Role: string(m.Role), Since: m.CreatedAt}
}

type putDTO struct {
	Role string `json:"role" binding:"required" enum:"viewer,dev,maintainer"`
}

type memberParams struct {
	Service string `path:"service"`
	Login   string `path:"login"`
}

type listParams struct {
	Service string `path:"service"`
	apispec.ListParams
}

func (h MembersHandler) List(c *gin.Context) {
	load := func() ([]entities.Member, error) {
		return h.members.List(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"))
	}
	apispec.RespondWindow(c, load, memberKey, toDTO)
}

func memberKey(m entities.Member) string {
	return m.User.Login
}

func (h MembersHandler) Put(c *gin.Context) {
	var body putDTO
	if !httperror.BindStrict(c, &body) {
		return
	}
	member, err := h.members.Put(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("login"), authz.Role(body.Role))
	apispec.Respond(c, http.StatusOK, toDTO(member), err)
}

func (h MembersHandler) Remove(c *gin.Context) {
	if err := h.members.Remove(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("login")); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func RegisterMembersRoutes(api httpserver.API, h MembersHandler) {
	api.Handle(
		apispec.Operation{ID: "listMembers", Method: http.MethodGet, Path: "/services/:service/members", Summary: "List who has a role on a service, in the order they got it",
			Scope: scope.Read, Params: listParams{}, Status: http.StatusOK, Response: apispec.Page[memberDTO]{}, Handler: h.List},
		apispec.Operation{ID: "putMember", Method: http.MethodPut, Path: "/services/:service/members/:login", Summary: "Give someone a role on a service or change it",
			Scope: scope.ServicesAdmin, Params: memberParams{}, Body: putDTO{}, Status: http.StatusOK, Response: memberDTO{}, Handler: h.Put},
		apispec.Operation{ID: "removeMember", Method: http.MethodDelete, Path: "/services/:service/members/:login", Summary: "Take away someone's role on a service",
			Scope: scope.ServicesAdmin, Params: memberParams{}, Status: http.StatusNoContent, Handler: h.Remove},
	)
}
