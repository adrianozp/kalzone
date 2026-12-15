package audit

import (
	"context"
	"net/http"
	"time"

	entities "github.com/adrianozp/kalzone/app/governance/audit/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/gin-gonic/gin"
)

const pageSize = 30

type Events interface {
	ListFor(ctx context.Context, a actor.Actor, filter entities.Filter) ([]entities.Event, error)
}

type FilterResolver interface {
	Resolve(ctx context.Context, query entities.Query) (entities.Filter, error)
}

type Services interface {
	ListFor(ctx context.Context, a actor.Actor) ([]catalog.Service, error)
}

type data struct {
	Query    entities.Query
	Activity []web.Activity
	Older    string
	Services []catalog.Service
	Envs     []catalog.Environment
}

type AuditHandler struct {
	renderer *web.Renderer
	views    web.Views
	events   Events
	resolver FilterResolver
	services Services
}

func NewAuditHandler(renderer *web.Renderer, views web.Views, events Events, resolver FilterResolver, services Services) AuditHandler {
	return AuditHandler{renderer: renderer, views: views, events: events, resolver: resolver, services: services}
}

func (h AuditHandler) Show(c *gin.Context) {
	d, err := h.build(c.Request.Context(), requestctx.ActorFrom(c), queryFrom(c))
	if err != nil {
		web.ErrorPage(c, h.renderer, err)
		return
	}
	h.renderer.Render(c, http.StatusOK, "audit", web.Page{Title: "Audit log", Nav: "audit", Data: d})
}

func (h AuditHandler) build(ctx context.Context, a actor.Actor, q entities.Query) (data, error) {
	d, err := h.options(ctx, a)
	if err != nil {
		return data{}, err
	}
	d.Query = q
	filter, err := h.resolver.Resolve(ctx, q)
	if err != nil {
		return d, nil
	}
	events, err := h.events.ListFor(ctx, a, filter)
	d.Activity = web.ActivityFrom(events)
	if len(events) == pageSize {
		d.Older = events[len(events)-1].At.Format(time.RFC3339Nano)
	}
	return d, err
}

func (h AuditHandler) options(ctx context.Context, a actor.Actor) (data, error) {
	services, err := h.services.ListFor(ctx, a)
	if err != nil {
		return data{}, err
	}
	envs, err := h.views.Environments(ctx)
	return data{Services: services, Envs: envs}, err
}

func queryFrom(c *gin.Context) entities.Query {
	q := entities.Query{Service: c.Query("service"), Actor: c.Query("actor"), Token: c.Query("token"), Environment: c.Query("env"), Limit: pageSize}
	if before, err := time.Parse(time.RFC3339Nano, c.Query("before")); err == nil {
		q.Before = &before
	}
	return q
}

func RegisterAuditRoutes(routes httpserver.Web, h AuditHandler) {
	routes.GET("/audit", h.Show)
}
