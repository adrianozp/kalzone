package accounts

import (
	"context"
	"net/http"
	"time"

	"github.com/adrianozp/kalzone/app/iam/identity/entities"
	usecase "github.com/adrianozp/kalzone/app/iam/identity/usecases/accounts"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type Invites interface {
	Create(ctx context.Context, a actor.Actor, serviceSlug, role string) (usecase.Invite, error)
	List(ctx context.Context, a actor.Actor, serviceSlug string) ([]entities.AccountLink, error)
	Revoke(ctx context.Context, a actor.Actor, serviceSlug, id string) error
}

type InvitesHandler struct {
	invites Invites
}

func NewInvitesHandler(invites Invites) InvitesHandler {
	return InvitesHandler{invites: invites}
}

type createInviteDTO struct {
	Role string `json:"role" binding:"required" enum:"viewer,dev,maintainer"`
}

type createdInviteDTO struct {
	ID        string    `json:"id"`
	Role      string    `json:"role" enum:"viewer,dev,maintainer"`
	ExpiresAt time.Time `json:"expires_at"`
	URL       string    `json:"url"`
}

type inviteDTO struct {
	ID        string    `json:"id"`
	Role      string    `json:"role" enum:"viewer,dev,maintainer"`
	CreatedBy string    `json:"created_by"`
	ExpiresAt time.Time `json:"expires_at"`
}

type serviceParams struct {
	Service string `path:"service"`
}

type inviteParams struct {
	Service string `path:"service"`
	ID      string `path:"id"`
}

type listInvitesParams struct {
	Service string `path:"service"`
	apispec.ListParams
}

func toInviteDTO(l entities.AccountLink) inviteDTO {
	return inviteDTO{ID: l.ID, Role: l.Role, CreatedBy: l.CreatedByLogin, ExpiresAt: l.ExpiresAt}
}

func inviteKey(l entities.AccountLink) string {
	return l.ID
}

func (h InvitesHandler) Create(c *gin.Context) {
	var body createInviteDTO
	if !httperror.BindStrict(c, &body) {
		return
	}
	invite, err := h.invites.Create(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), body.Role)
	created := createdInviteDTO{ID: invite.Link.ID, Role: invite.Link.Role, ExpiresAt: invite.Link.ExpiresAt, URL: invite.URL}
	apispec.Respond(c, http.StatusCreated, created, err)
}

func (h InvitesHandler) List(c *gin.Context) {
	load := func() ([]entities.AccountLink, error) {
		return h.invites.List(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"))
	}
	apispec.RespondWindow(c, load, inviteKey, toInviteDTO)
}

func (h InvitesHandler) Revoke(c *gin.Context) {
	if err := h.invites.Revoke(c.Request.Context(), requestctx.ActorFrom(c), c.Param("service"), c.Param("id")); err != nil {
		httperror.Abort(c, err)
		return
	}
	c.Status(http.StatusNoContent)
}

func RegisterInvitesRoutes(api httpserver.API, h InvitesHandler) {
	api.Handle(
		apispec.Operation{ID: "createInvite", Method: http.MethodPost, Path: "/services/:service/invites", Summary: "Create a one-time invite link that signs someone up with a role on the service; the url is shown only once",
			Scope: scope.ServicesAdmin, Params: serviceParams{}, Body: createInviteDTO{}, Status: http.StatusCreated, Response: createdInviteDTO{}, Handler: h.Create},
		apispec.Operation{ID: "listInvites", Method: http.MethodGet, Path: "/services/:service/invites", Summary: "List a service's pending invites, newest first",
			Scope: scope.ServicesAdmin, Params: listInvitesParams{}, Status: http.StatusOK, Response: apispec.Page[inviteDTO]{}, Handler: h.List},
		apispec.Operation{ID: "revokeInvite", Method: http.MethodDelete, Path: "/services/:service/invites/:id", Summary: "Revoke a pending invite so its link stops working",
			Scope: scope.ServicesAdmin, Params: inviteParams{}, Status: http.StatusNoContent, Handler: h.Revoke},
	)
}
