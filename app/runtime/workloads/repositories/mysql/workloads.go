package mysql

import "gorm.io/gorm"

type WorkloadRepository struct {
	db *gorm.DB
}

func NewWorkloadRepository(db *gorm.DB) WorkloadRepository {
	return WorkloadRepository{db: db}
}
