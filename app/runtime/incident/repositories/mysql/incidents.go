package mysql

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/incident/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"gorm.io/gorm"
)

var (
	errNotFound = apperror.NotFound("incident not found").WithHint("list incidents with GET /api/v1/incidents")
	errFinished = apperror.Conflict("the incident is already finished").WithHint("start a new incident with POST /api/v1/incidents")
)

type incident struct {
	ID          string `gorm:"primaryKey"`
	ServiceID   string
	Environment string
	Alert       string
	Services    string
	Status      string
	Report      string
	Actions     string
	TokenID     string
	StartedAt   time.Time
	EndedAt     *time.Time
}

func (incident) TableName() string { return "incidents" }

func fromIncident(i entities.Incident) (incident, error) {
	services, err := json.Marshal(nonNil(i.Services))
	if err != nil {
		return incident{}, err
	}
	actions, err := json.Marshal(nonNil(i.Actions))
	return incident{
		ID: i.ID, ServiceID: i.ServiceID, Environment: i.Environment, Alert: i.Alert, Services: string(services),
		Status: string(i.Status), Report: i.Report, Actions: string(actions), TokenID: i.TokenID, StartedAt: i.StartedAt, EndedAt: i.EndedAt,
	}, err
}

func (m incident) toEntity() (entities.Incident, error) {
	var services, actions []string
	if err := json.Unmarshal([]byte(m.Services), &services); err != nil {
		return entities.Incident{}, err
	}
	err := json.Unmarshal([]byte(m.Actions), &actions)
	return entities.Incident{
		ID: m.ID, ServiceID: m.ServiceID, Environment: m.Environment, Alert: m.Alert, Services: services, Status: entities.Status(m.Status),
		Report: m.Report, Actions: actions, TokenID: m.TokenID, StartedAt: m.StartedAt, EndedAt: m.EndedAt,
	}, err
}

func nonNil(items []string) []string {
	if items == nil {
		return []string{}
	}
	return items
}

type IncidentRepository struct {
	db *gorm.DB
}

func NewIncidentRepository(db *gorm.DB) IncidentRepository {
	return IncidentRepository{db: db}
}

func (r IncidentRepository) Create(ctx context.Context, i entities.Incident) error {
	model, err := fromIncident(i)
	if err != nil {
		return err
	}
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r IncidentRepository) Get(ctx context.Context, id string) (entities.Incident, error) {
	var model incident
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entities.Incident{}, errNotFound
	}
	if err != nil {
		return entities.Incident{}, err
	}
	return model.toEntity()
}

func (r IncidentRepository) Finish(ctx context.Context, i entities.Incident) error {
	model, err := fromIncident(i)
	if err != nil {
		return err
	}
	result := r.db.WithContext(ctx).Model(&incident{}).Where("id = ? AND status = ?", i.ID, entities.Investigating).
		Select("status", "report", "actions", "ended_at").Updates(model)
	if result.Error == nil && result.RowsAffected == 0 {
		return errFinished
	}
	return result.Error
}

func (r IncidentRepository) List(ctx context.Context, f entities.Filter) ([]entities.Incident, error) {
	var models []incident
	err := filtered(r.db.WithContext(ctx), f).Order("started_at DESC, id DESC").Limit(f.Limit).Find(&models).Error
	if err != nil {
		return nil, err
	}
	result := make([]entities.Incident, 0, len(models))
	for _, m := range models {
		i, err := m.toEntity()
		if err != nil {
			return nil, err
		}
		result = append(result, i)
	}
	return result, nil
}

func filtered(tx *gorm.DB, f entities.Filter) *gorm.DB {
	if !f.AllServices {
		tx = tx.Where("service_id IN ?", f.ServiceIDs)
	}
	tx = whereSet(tx, "service_id = ?", f.ServiceID)
	tx = whereSet(tx, "status = ?", string(f.Status))
	return before(tx, f)
}

func before(tx *gorm.DB, f entities.Filter) *gorm.DB {
	if f.Before == nil {
		return tx
	}
	return tx.Where("started_at < ? OR (started_at = ? AND id < ?)", *f.Before, *f.Before, f.BeforeID)
}

func whereSet(tx *gorm.DB, query, value string) *gorm.DB {
	if value == "" {
		return tx
	}
	return tx.Where(query, value)
}
