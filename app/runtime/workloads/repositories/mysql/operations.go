package mysql

import (
	"context"
	"errors"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
	"gorm.io/gorm"
)

const (
	noAgentPickedItUp = "no agent picked it up"
	agentWentSilent   = "the agent did not report back"
)

var (
	errOperationNotFound = apperror.NotFound("operation not found")
	errOperationChanged  = apperror.Conflict("the operation changed meanwhile, reload and try again")
)

type operation struct {
	ID          string `gorm:"primaryKey"`
	ServiceID   string
	Environment string
	Workload    string
	Kind        string
	CPUMillis   *int
	MemoryMB    *int
	Status      string
	Agent       string
	Error       string
	ActorID     string
	TokenID     string
	CreatedAt   time.Time
	FinishedAt  *time.Time
}

func (operation) TableName() string { return "runtime_operations" }

func fromOperation(o workloads.Operation) operation {
	return operation{
		ID: o.ID, ServiceID: o.ServiceID, Environment: o.Environment, Workload: o.Workload, Kind: string(o.Kind),
		CPUMillis: o.CPUMillis, MemoryMB: o.MemoryMB, Status: string(o.Status), Agent: o.Agent, Error: o.Error,
		ActorID: o.ActorID, TokenID: o.TokenID, CreatedAt: o.CreatedAt, FinishedAt: o.FinishedAt,
	}
}

func (m operation) toEntity() workloads.Operation {
	return workloads.Operation{
		ID: m.ID, ServiceID: m.ServiceID, Environment: m.Environment, Workload: m.Workload, Kind: workloads.OperationKind(m.Kind),
		CPUMillis: m.CPUMillis, MemoryMB: m.MemoryMB, Status: workloads.OperationStatus(m.Status), Agent: m.Agent, Error: m.Error,
		ActorID: m.ActorID, TokenID: m.TokenID, CreatedAt: m.CreatedAt, FinishedAt: m.FinishedAt,
	}
}

type OperationRepository struct {
	db *gorm.DB
}

func NewOperationRepository(db *gorm.DB) OperationRepository {
	return OperationRepository{db: db}
}

func (r OperationRepository) CreateOperation(ctx context.Context, o workloads.Operation) error {
	model := fromOperation(o)
	return r.db.WithContext(ctx).Create(&model).Error
}

func (r OperationRepository) OldestPendingOperation(ctx context.Context) (workloads.Operation, bool, error) {
	var model operation
	err := r.db.WithContext(ctx).Where("status = ?", workloads.OperationPending).Order("created_at").Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return workloads.Operation{}, false, nil
	}
	return model.toEntity(), err == nil, err
}

func (r OperationRepository) TransitionOperation(ctx context.Context, o workloads.Operation, from workloads.OperationStatus) error {
	result := r.db.WithContext(ctx).Model(&operation{}).Where("id = ? AND status = ?", o.ID, from).
		Select("status", "agent", "error", "finished_at").Updates(fromOperation(o))
	if result.Error == nil && result.RowsAffected == 0 {
		return errOperationChanged
	}
	return result.Error
}

func (r OperationRepository) ActiveResizes(ctx context.Context) ([]workloads.Operation, error) {
	var models []operation
	err := r.db.WithContext(ctx).Where("kind = ? AND status IN ?", workloads.OperationResize, []workloads.OperationStatus{workloads.OperationPending, workloads.OperationInProgress}).
		Order("created_at").Find(&models).Error
	result := make([]workloads.Operation, 0, len(models))
	for _, m := range models {
		result = append(result, m.toEntity())
	}
	return result, err
}

func (r OperationRepository) GetOperation(ctx context.Context, id string) (workloads.Operation, error) {
	var model operation
	err := r.db.WithContext(ctx).Where("id = ?", id).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return workloads.Operation{}, errOperationNotFound
	}
	return model.toEntity(), err
}

func (r OperationRepository) ExpirePendingOperations(ctx context.Context, before time.Time) (int, error) {
	return r.expire(ctx, workloads.OperationPending, before, noAgentPickedItUp)
}

func (r OperationRepository) ExpireInProgressOperations(ctx context.Context, before time.Time) (int, error) {
	return r.expire(ctx, workloads.OperationInProgress, before, agentWentSilent)
}

func (r OperationRepository) expire(ctx context.Context, status workloads.OperationStatus, before time.Time, reason string) (int, error) {
	result := r.db.WithContext(ctx).Model(&operation{}).Where("status = ? AND created_at < ?", status, before).
		Updates(map[string]any{"status": workloads.OperationFailed, "error": reason, "finished_at": clock.Now().UTC()})
	return int(result.RowsAffected), result.Error
}
