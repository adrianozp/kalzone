package mysql

import (
	"context"
	"errors"

	"github.com/adrianozp/kalzone/app/iam/access/entities"
	"github.com/adrianozp/kalzone/app/iam/authz"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type RoleRepository struct {
	db *gorm.DB
}

func NewRoleRepository(db *gorm.DB) RoleRepository {
	return RoleRepository{db: db}
}

func (r RoleRepository) Put(ctx context.Context, g entities.Grant) error {
	model := serviceRole{ServiceID: g.ServiceID, UserID: g.UserID, Role: string(g.Role), CreatedAt: g.CreatedAt}
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		DoUpdates: clause.AssignmentColumns([]string{"role"}),
	}).Create(&model).Error
}

func (r RoleRepository) Delete(ctx context.Context, serviceID, userID string) error {
	return r.db.WithContext(ctx).Where("service_id = ? AND user_id = ?", serviceID, userID).Delete(&serviceRole{}).Error
}

func (r RoleRepository) Grant(ctx context.Context, serviceID, userID string) (entities.Grant, bool, error) {
	var model serviceRole
	err := r.db.WithContext(ctx).Where("service_id = ? AND user_id = ?", serviceID, userID).Take(&model).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return entities.Grant{}, false, nil
	}
	return model.toEntity(), err == nil, err
}

func (r RoleRepository) GrantsOfService(ctx context.Context, serviceID string) ([]entities.Grant, error) {
	return r.grants(r.db.WithContext(ctx).Where("service_id = ?", serviceID))
}

func (r RoleRepository) GrantsOfUser(ctx context.Context, userID string) ([]entities.Grant, error) {
	return r.grants(r.db.WithContext(ctx).Where("user_id = ?", userID))
}

func (r RoleRepository) GrantsOn(ctx context.Context, serviceIDs []string) ([]entities.Grant, error) {
	return r.grants(r.db.WithContext(ctx).Where("service_id IN ?", serviceIDs))
}

func (r RoleRepository) CountMaintainers(ctx context.Context, serviceID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&serviceRole{}).
		Where("service_id = ? AND role = ?", serviceID, authz.RoleMaintainer).Count(&count).Error
	return count, err
}

func (r RoleRepository) grants(tx *gorm.DB) ([]entities.Grant, error) {
	var models []serviceRole
	if err := tx.Order("created_at").Find(&models).Error; err != nil {
		return nil, err
	}
	result := make([]entities.Grant, 0, len(models))
	for _, m := range models {
		result = append(result, m.toEntity())
	}
	return result, nil
}
