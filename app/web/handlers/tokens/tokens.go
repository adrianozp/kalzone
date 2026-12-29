package tokens

import (
	"cmp"
	"context"
	"net/http"
	"strconv"
	"strings"
	"time"

	identity "github.com/adrianozp/kalzone/app/iam/identity/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type Tokens interface {
	List(ctx context.Context, a actor.Actor) ([]identity.AccessToken, error)
	ListAll(ctx context.Context, a actor.Actor) ([]identity.AccessToken, error)
	Create(ctx context.Context, a actor.Actor, d identity.TokenDraft) (identity.IssuedToken, error)
	Revoke(ctx context.Context, a actor.Actor, id string) error
}

type Services interface {
	ListFor(ctx context.Context, a actor.Actor) ([]catalog.Service, error)
}

type Row struct {
	Token    identity.AccessToken
	Services []string
	Owner    string
	Status   string
	LastUsed time.Time
}

type data struct {
	Mine       []Row
	Everyone   []Row
	Scopes     []scope.Scope
	Services   []catalog.Service
	IsAdmin    bool
	Issued     string
	IssuedName string
}

type TokensHandler struct {
	renderer *web.Renderer
	views    web.Views
	tokens   Tokens
	services Services
}

func NewTokensHandler(renderer *web.Renderer, views web.Views, tokens Tokens, services Services) TokensHandler {
	return TokensHandler{renderer: renderer, views: views, tokens: tokens, services: services}
}

func (h TokensHandler) Show(c *gin.Context) {
	h.render(c, identity.IssuedToken{})
}

func (h TokensHandler) Create(c *gin.Context) {
	issued, err := h.tokens.Create(c.Request.Context(), requestctx.ActorFrom(c), draftFrom(c))
	if err != nil {
		web.Fail(c, err)
		return
	}
	c.Header("Cache-Control", "no-store")
	h.render(c, issued)
}

func (h TokensHandler) Revoke(c *gin.Context) {
	if err := h.tokens.Revoke(c.Request.Context(), requestctx.ActorFrom(c), c.Param("id")); err != nil {
		web.Fail(c, err)
		return
	}
	web.Done(c, "/tokens", "Token revoked")
}

func draftFrom(c *gin.Context) identity.TokenDraft {
	days, _ := strconv.Atoi(c.PostForm("expires_in_days"))
	return identity.TokenDraft{
		Name: strings.TrimSpace(c.PostForm("name")), Scopes: c.PostFormArray("scopes"),
		Services: c.PostFormArray("services"),
		Bypass:   c.PostForm("bypass") == "on", ExpiresInDays: days,
	}
}

func (h TokensHandler) render(c *gin.Context, issued identity.IssuedToken) {
	d, err := h.build(c.Request.Context(), requestctx.ActorFrom(c))
	if err != nil {
		web.ErrorPage(c, h.renderer, err)
		return
	}
	d.Issued, d.IssuedName = issued.Secret, issued.Token.Name
	h.renderer.Render(c, http.StatusOK, "tokens", web.Page{Title: "Access tokens", Nav: "tokens", Data: d})
}

func (h TokensHandler) build(ctx context.Context, a actor.Actor) (data, error) {
	services, err := h.services.ListFor(ctx, a)
	if err != nil {
		return data{}, err
	}
	d := data{Scopes: scope.All, Services: services, IsAdmin: a.Admin}
	return h.withTokens(ctx, a, d)
}

func (h TokensHandler) withTokens(ctx context.Context, a actor.Actor, d data) (data, error) {
	mine, err := h.tokens.List(ctx, a)
	if err != nil {
		return data{}, err
	}
	if d.Mine, err = h.rows(ctx, mine); err != nil || !a.Admin {
		return d, err
	}
	everyone, err := h.tokens.ListAll(ctx, a)
	if err != nil {
		return data{}, err
	}
	d.Everyone, err = h.rows(ctx, everyone)
	return d, err
}

func (h TokensHandler) rows(ctx context.Context, list []identity.AccessToken) ([]Row, error) {
	owners, err := h.views.UsersByID(ctx, ownerIDs(list))
	if err != nil {
		return nil, err
	}
	named, err := h.views.ServicesByID(ctx, namedIDs(list))
	if err != nil {
		return nil, err
	}
	now := clock.Now()
	result := make([]Row, 0, len(list))
	for _, t := range list {
		row := rowOf(t, owners[t.OwnerID].Login, now)
		row.Services = slugsOf(t.ServiceIDs, named)
		result = append(result, row)
	}
	return result, nil
}

func rowOf(t identity.AccessToken, owner string, now time.Time) Row {
	row := Row{Token: t, Owner: owner, Status: statusOf(t, now)}
	if t.LastUsedAt != nil {
		row.LastUsed = *t.LastUsedAt
	}
	return row
}

func namedIDs(list []identity.AccessToken) []string {
	ids := []string{}
	for _, t := range list {
		ids = append(ids, t.ServiceIDs...)
	}
	return ids
}

func slugsOf(ids []string, named map[string]catalog.Service) []string {
	slugs := make([]string, 0, len(ids))
	for _, id := range ids {
		slugs = append(slugs, cmp.Or(named[id].Slug, "deleted service"))
	}
	return slugs
}

func ownerIDs(list []identity.AccessToken) []string {
	ids := make([]string, 0, len(list))
	for _, t := range list {
		ids = append(ids, t.OwnerID)
	}
	return ids
}

func statusOf(t identity.AccessToken, now time.Time) string {
	switch {
	case t.RevokedAt != nil:
		return "revoked"
	case !now.Before(t.ExpiresAt):
		return "expired"
	}
	return "active"
}

func RegisterTokensRoutes(routes httpserver.Web, h TokensHandler) {
	routes.GET("/tokens", h.Show)
	routes.POST("/tokens", h.Create)
	routes.POST("/tokens/:id/revoke", h.Revoke)
}
