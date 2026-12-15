package databases

import (
	"context"
	"slices"
	"time"

	"github.com/adrianozp/kalzone/app/resources/database/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

type AttachmentView struct {
	Service    string
	AttachedAt time.Time
	DetachedAt *time.Time
	Draining   bool
}

var errNotVisible = apperror.NotFound("database not found").WithHint("list databases with GET /api/v1/databases")

func (u DatabasesUsecase) GetFor(ctx context.Context, a actor.Actor, environment, name string) (entities.Database, error) {
	db, err := u.store.Get(ctx, environment, name)
	if err != nil {
		return entities.Database{}, err
	}
	seen, err := u.sees(ctx, a, db)
	if err == nil && !seen {
		return entities.Database{}, errNotVisible
	}
	return db, err
}

func (u DatabasesUsecase) ListFor(ctx context.Context, a actor.Actor, environment string) ([]entities.Database, error) {
	list, err := u.store.List(ctx, environment)
	if err != nil {
		return nil, err
	}
	visible := []entities.Database{}
	for _, db := range list {
		seen, err := u.sees(ctx, a, db)
		if err != nil {
			return nil, err
		}
		if seen {
			visible = append(visible, db)
		}
	}
	return visible, nil
}

func (u DatabasesUsecase) sees(ctx context.Context, a actor.Actor, db entities.Database) (bool, error) {
	if a.Unscoped() {
		return true, nil
	}
	attachments, err := u.store.Attachments(ctx, db.ID)
	return slices.ContainsFunc(attachments, func(at entities.Attachment) bool { return at.Active() && a.Sees(at.ServiceID) }), err
}

func (u DatabasesUsecase) AttachmentsFor(ctx context.Context, a actor.Actor, environment, name string) ([]AttachmentView, error) {
	db, err := u.GetFor(ctx, a, environment, name)
	if err != nil {
		return nil, err
	}
	attachments, err := u.store.Attachments(ctx, db.ID)
	if err != nil {
		return nil, err
	}
	views := make([]AttachmentView, 0, len(attachments))
	for _, at := range attachments {
		view, err := u.viewOf(ctx, at)
		if err != nil {
			return nil, err
		}
		views = append(views, view)
	}
	return views, nil
}

func (u DatabasesUsecase) viewOf(ctx context.Context, at entities.Attachment) (AttachmentView, error) {
	slug, err := u.slugOf(ctx, at.ServiceID)
	if err != nil || at.Active() {
		return AttachmentView{Service: slug, AttachedAt: at.AttachedAt}, err
	}
	draining, err := u.running.RunsSince(ctx, at.ServiceID, at.Environment, *at.DetachedAt)
	return AttachmentView{Service: slug, AttachedAt: at.AttachedAt, DetachedAt: at.DetachedAt, Draining: draining}, err
}

func (u DatabasesUsecase) All(ctx context.Context) ([]entities.Database, error) {
	return u.store.List(ctx, "")
}
