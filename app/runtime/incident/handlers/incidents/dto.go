package incidents

import (
	"time"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/app/runtime/incident/usecases/incidents"
	"github.com/adrianozp/kalzone/internal/apispec"
)

type IncidentDTO struct {
	ID          string     `json:"id"`
	Service     string     `json:"service" description:"slug of the alerting service"`
	Environment string     `json:"environment"`
	Alert       string     `json:"alert"`
	Services    []string   `json:"services" description:"slugs of other services involved"`
	Status      string     `json:"status" enum:"investigating,fixed,escalated,failed"`
	Report      string     `json:"report"`
	Actions     []string   `json:"actions"`
	TokenID     string     `json:"token_id,omitempty" description:"the token that recorded the incident; empty for a browser session"`
	StartedAt   time.Time  `json:"started_at"`
	EndedAt     *time.Time `json:"ended_at,omitempty"`
}

type createDTO struct {
	Service     string   `json:"service" binding:"required" description:"slug of the alerting service"`
	Environment string   `json:"environment" binding:"required" description:"environment slug"`
	Alert       string   `json:"alert" binding:"required" maxLength:"255" description:"name of the alert being handled"`
	Services    []string `json:"services" description:"slugs of other services involved, each one you have a role on"`
}

type finishDTO struct {
	Status  string   `json:"status" binding:"required" enum:"fixed,escalated,failed"`
	Report  string   `json:"report" maxLength:"16384" description:"what was seen and why, at most 16 KiB"`
	Actions []string `json:"actions" maxItems:"20" description:"short descriptions of what was done, at most 500 characters each"`
}

type incidentParams struct {
	ID string `path:"id"`
}

type listParams struct {
	Service string `query:"service" description:"only incidents of this service slug"`
	Status  string `query:"status" enum:"investigating,fixed,escalated,failed" description:"only incidents in this status"`
	apispec.ListParams
}

func (d createDTO) draft() incidents.Draft {
	return incidents.Draft{Service: d.Service, Environment: d.Environment, Alert: d.Alert, Services: d.Services}
}

func (d finishDTO) outcome() incidents.Outcome {
	return incidents.Outcome{Status: entities.Status(d.Status), Report: d.Report, Actions: d.Actions}
}

func toDTO(i entities.Incident, service string) IncidentDTO {
	return IncidentDTO{
		ID: i.ID, Service: service, Environment: i.Environment, Alert: i.Alert, Services: i.Services, Status: string(i.Status),
		Report: i.Report, Actions: i.Actions, TokenID: i.TokenID, StartedAt: i.StartedAt, EndedAt: i.EndedAt,
	}
}
