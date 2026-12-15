package mysql

import (
	"context"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"gorm.io/gorm/clause"
)

type agent struct {
	Name       string `gorm:"primaryKey"`
	Version    string
	LastSeenAt time.Time
}

func (agent) TableName() string { return "agents" }

func (r WorkloadRepository) TouchAgent(ctx context.Context, a workloads.Agent) error {
	model := agent{Name: a.Name, Version: a.Version, LastSeenAt: a.LastSeenAt}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{UpdateAll: true}).Create(&model).Error
}

func (r WorkloadRepository) Agents(ctx context.Context) ([]workloads.Agent, error) {
	var models []agent
	if err := r.db.WithContext(ctx).Order("name").Find(&models).Error; err != nil {
		return nil, err
	}
	result := make([]workloads.Agent, 0, len(models))
	for _, m := range models {
		result = append(result, workloads.Agent{Name: m.Name, Version: m.Version, LastSeenAt: m.LastSeenAt})
	}
	return result, nil
}
