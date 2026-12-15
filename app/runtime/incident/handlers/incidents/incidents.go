package incidents

import (
	"context"
	"net/http"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/app/runtime/incident/usecases/incidents"
	"github.com/adrianozp/kalzone/internal/apispec"
	"github.com/adrianozp/kalzone/internal/httperror"
	"github.com/adrianozp/kalzone/internal/httpserver"
	"github.com/adrianozp/kalzone/internal/requestctx"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/page"
	"github.com/adrianozp/kalzone/pkg/scope"
	"github.com/gin-gonic/gin"
)

type Incidents interface {
	Start(ctx context.Context, a actor.Actor, d incidents.Draft) (entities.Incident, error)
	Finish(ctx context.Context, a actor.Actor, id string, o incidents.Outcome) (entities.Incident, error)
	GetFor(ctx context.Context, a actor.Actor, id string) (entities.Incident, error)
	PageFor(ctx context.Context, a actor.Actor, serviceSlug string, status entities.Status, p page.Request) (page.Page[entities.Incident], error)
}

type ServiceNames interface {
	ServiceSlug(ctx context.Context, id string) (string, error)
}

type IncidentsHandler struct {
	incidents Incidents
	services  ServiceNames
}

func NewIncidentsHandler(incidents Incidents, services ServiceNames) IncidentsHandler {
	return IncidentsHandler{incidents: incidents, services: services}
}

func RegisterIncidentsRoutes(api httpserver.API, h IncidentsHandler) {
	api.Handle(operations(h)...)
}

func operations(h IncidentsHandler) []apispec.Operation {
	return []apispec.Operation{
		{ID: "createIncident", Method: http.MethodPost, Path: "/incidents", Summary: "Open an incident for an alert the remediation agent is handling; it starts as investigating",
			Scope: scope.Remediate, Body: createDTO{}, Status: http.StatusCreated, Response: IncidentDTO{}, Handler: h.Create},
		{ID: "finishIncident", Method: http.MethodPatch, Path: "/incidents/:id", Summary: "Close an incident as fixed, escalated or failed with the report and the actions taken; once, a finished incident cannot change",
			Scope: scope.Remediate, Params: incidentParams{}, Body: finishDTO{}, Status: http.StatusOK, Response: IncidentDTO{}, Handler: h.Finish},
		{ID: "listIncidents", Method: http.MethodGet, Path: "/incidents", Summary: "List the incidents you can see, newest first, by service and status",
			Scope: scope.Read, Params: listParams{}, Status: http.StatusOK, Response: apispec.Page[IncidentDTO]{}, Handler: h.List},
		{ID: "getIncident", Method: http.MethodGet, Path: "/incidents/:id", Summary: "Show an incident with its report and actions",
			Scope: scope.Read, Params: incidentParams{}, Status: http.StatusOK, Response: IncidentDTO{}, Handler: h.Get},
	}
}

func (h IncidentsHandler) Create(c *gin.Context) {
	var body createDTO
	if !httperror.BindStrict(c, &body) {
		return
	}
	i, err := h.incidents.Start(c.Request.Context(), requestctx.ActorFrom(c), body.draft())
	h.respond(c, http.StatusCreated, i, err)
}

func (h IncidentsHandler) Finish(c *gin.Context) {
	var body finishDTO
	if !httperror.BindStrict(c, &body) {
		return
	}
	i, err := h.incidents.Finish(c.Request.Context(), requestctx.ActorFrom(c), c.Param("id"), body.outcome())
	h.respond(c, http.StatusOK, i, err)
}

func (h IncidentsHandler) Get(c *gin.Context) {
	i, err := h.incidents.GetFor(c.Request.Context(), requestctx.ActorFrom(c), c.Param("id"))
	h.respond(c, http.StatusOK, i, err)
}

func (h IncidentsHandler) List(c *gin.Context) {
	a := requestctx.ActorFrom(c)
	load := func(p page.Request) (page.Page[entities.Incident], error) {
		return h.incidents.PageFor(c.Request.Context(), a, c.Query("service"), entities.Status(c.Query("status")), p)
	}
	apispec.RespondPage(c, load, h.converter(c.Request.Context()))
}

func (h IncidentsHandler) converter(ctx context.Context) func(entities.Incident) IncidentDTO {
	slugs := map[string]string{}
	return func(i entities.Incident) IncidentDTO {
		if _, known := slugs[i.ServiceID]; !known {
			slugs[i.ServiceID], _ = h.services.ServiceSlug(ctx, i.ServiceID)
		}
		return toDTO(i, slugs[i.ServiceID])
	}
}

func (h IncidentsHandler) respond(c *gin.Context, status int, i entities.Incident, err error) {
	if err != nil {
		httperror.Abort(c, err)
		return
	}
	slug, err := h.services.ServiceSlug(c.Request.Context(), i.ServiceID)
	apispec.Respond(c, status, toDTO(i, slug), err)
}
