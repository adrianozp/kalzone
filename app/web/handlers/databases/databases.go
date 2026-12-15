package databases

import (
	"context"
	"net/http"

	"github.com/adrianozp/kalzone/app/resources/database/entities"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	catalog "github.com/adrianozp/kalzone/app/services/catalog/entities"
	"github.com/adrianozp/kalzone/app/web"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/gin-gonic/gin"
)

type Databases interface {
	Create(ctx context.Context, a actor.Actor, d databases.Draft) (entities.Database, error)
	Attach(ctx context.Context, a actor.Actor, environment, name, serviceSlug string) (entities.Database, error)
	Detach(ctx context.Context, a actor.Actor, environment, name, serviceSlug string) (entities.Database, error)
	Delete(ctx context.Context, a actor.Actor, environment, name string) error
	GetFor(ctx context.Context, a actor.Actor, environment, name string) (entities.Database, error)
	ListFor(ctx context.Context, a actor.Actor, environment string) ([]entities.Database, error)
	AttachmentsFor(ctx context.Context, a actor.Actor, environment, name string) ([]databases.AttachmentView, error)
	Endpoint() databases.Endpoint
}

type Services interface {
	ListFor(ctx context.Context, a actor.Actor) ([]catalog.Service, error)
}

type DatabasesHandler struct {
	renderer  *web.Renderer
	views     web.Views
	databases Databases
	services  Services
	grafana   web.Grafana
}

func NewDatabasesHandler(renderer *web.Renderer, views web.Views, databases Databases, services Services, grafana web.Grafana) DatabasesHandler {
	return DatabasesHandler{renderer: renderer, views: views, databases: databases, services: services, grafana: grafana}
}

func (h DatabasesHandler) Show(c *gin.Context) {
	v, err := h.detail(c.Request.Context(), requestctx.ActorFrom(c), c.Param("env"), c.Param("name"))
	if err != nil {
		web.ErrorPage(c, h.renderer, err)
		return
	}
	h.renderer.Render(c, http.StatusOK, "database", web.Page{Title: v.Database.Name + " · " + v.Database.Environment, Nav: "databases", Data: v})
}

func (h DatabasesHandler) New(c *gin.Context) {
	h.renderer.Render(c, http.StatusOK, "database_new", web.Page{Title: "New database", Nav: "databases", Data: newView{MaxConnections: 10}})
}

func RegisterDatabasesRoutes(routes httpserver.Web, h DatabasesHandler) {
	routes.GET("/resources/new/database", h.New)
	routes.POST("/resources/databases", h.Create)
	routes.GET("/resources/databases/:env/:name", h.Show)
	routes.POST("/resources/databases/:env/:name/attach", h.Attach)
	routes.POST("/resources/databases/:env/:name/detach/:service", h.Detach)
	routes.POST("/resources/databases/:env/:name/delete", h.Delete)
}
