package services

import (
	"context"
	"net/http"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/gin-gonic/gin"
)

type Services interface {
	List(ctx context.Context, filter catalog.ServiceFilter) ([]catalog.Service, error)
	Create(ctx context.Context, a actor.Actor, n catalog.NewService) (catalog.Service, error)
}

type Platform interface {
	Component(ctx context.Context, name string) (workloads.PlatformComponent, error)
}

type listData struct {
	Rows      []Row
	Sorts     []SortOption
	View      View
	Platform  *workloads.PlatformComponent
	Prod      catalog.Environment
	Catalog   int
	Total     int
	Broken    int
	Deploying int
}

type ServicesHandler struct {
	renderer *web.Renderer
	views    web.Views
	statuses web.Statuses
	services Services
	platform Platform
	secure   bool
}

func NewServicesHandler(cfg config.Config, renderer *web.Renderer, views web.Views, statuses web.Statuses, services Services, platform Platform) ServicesHandler {
	return ServicesHandler{renderer: renderer, views: views, statuses: statuses, services: services, platform: platform, secure: cfg.SecureCookies()}
}

func (h ServicesHandler) List(c *gin.Context) {
	if c.Query("view") != "" {
		h.saveView(c)
		return
	}
	raw, _ := c.Cookie(viewCookie)
	d, err := h.list(c.Request.Context(), requestctx.ActorFrom(c), decodeView(raw))
	if err != nil {
		web.ErrorPage(c, h.renderer, err)
		return
	}
	h.renderer.Render(c, http.StatusOK, "services", web.Page{Title: "Services", Nav: "services", Data: d})
}

func (h ServicesHandler) saveView(c *gin.Context) {
	v := newView(c.Query("sort"))
	c.SetSameSite(http.SameSiteLaxMode)
	c.SetCookie(viewCookie, v.Encode(), viewMaxAge, "/services", "", h.secure, true)
	c.Redirect(http.StatusSeeOther, "/services")
}

func (h ServicesHandler) list(ctx context.Context, a actor.Actor, v View) (listData, error) {
	d, services, err := h.catalog(ctx, a)
	if err != nil {
		return listData{}, err
	}
	statuses, err := h.statuses.Now(ctx, a, services, d.Prod.Slug)
	if err != nil {
		return listData{}, err
	}
	roles, err := h.views.MyRoles(ctx, a.UserID)
	d.View, d.Sorts, d.Catalog = v, sortOptions, len(statuses)
	d.Rows = rows(statuses, roles, v.Sort)
	d.Total = len(d.Rows)
	d.Broken, d.Deploying = counts(d.Rows)
	return d, err
}

func (h ServicesHandler) catalog(ctx context.Context, a actor.Actor) (listData, []catalog.Service, error) {
	all, err := h.services.List(ctx, catalog.ServiceFilter{})
	if err != nil {
		return listData{}, nil, err
	}
	envs, err := h.views.Environments(ctx)
	if err != nil {
		return listData{}, nil, err
	}
	prod, _ := web.ProdEnvironment(envs)
	platform, err := h.controlPlane(ctx, a)
	return listData{Prod: prod, Platform: platform}, visible(a, all), err
}

func visible(a actor.Actor, all []catalog.Service) []catalog.Service {
	shown := []catalog.Service{}
	for _, s := range all {
		if a.Sees(s.ID) {
			shown = append(shown, s)
		}
	}
	return shown
}

func counts(rows []Row) (int, int) {
	broken, deploying := 0, 0
	for _, st := range rows {
		if st.Broken() {
			broken++
		}
		if st.Running() != nil {
			deploying++
		}
	}
	return broken, deploying
}

func (h ServicesHandler) controlPlane(ctx context.Context, a actor.Actor) (*workloads.PlatformComponent, error) {
	if !a.Admin {
		return nil, nil
	}
	c, err := h.platform.Component(ctx, workloads.PlatformControlPlane)
	if apperror.CodeOf(err) == apperror.CodeNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

func (h ServicesHandler) New(c *gin.Context) {
	h.renderer.Render(c, http.StatusOK, "service_new", web.Page{Title: "New service", Nav: "services"})
}

func (h ServicesHandler) Create(c *gin.Context) {
	service, err := h.services.Create(c.Request.Context(), requestctx.ActorFrom(c), catalog.NewService{
		Slug: c.PostForm("slug"), Name: c.PostForm("name"), Description: c.PostForm("description"),
		GitHubRepo: c.PostForm("github_repo"), ImageRepository: c.PostForm("image_repository"),
	})
	if err != nil {
		web.Fail(c, err)
		return
	}
	web.Done(c, "/services/"+service.Slug, "Service "+service.Name+" created")
}

func RegisterServicesRoutes(routes httpserver.Web, h ServicesHandler) {
	routes.GET("/services", h.List)
	routes.GET("/services/new", h.New)
	routes.POST("/services", h.Create)
}
