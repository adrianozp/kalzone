package configs

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/approval"
)

func (u ConfigUsecase) Patch(ctx context.Context, a actor.Actor, serviceSlug, environment string, patch []byte) (entities.Revision, error) {
	e, err := u.editable(ctx, a, authz.EditConfig, serviceSlug, environment)
	if err != nil {
		return entities.Revision{}, err
	}
	cs, err := entities.PatchChangeSet(e.current, patch)
	if err != nil {
		return entities.Revision{}, err
	}
	return u.change(ctx, a, e, approval.KindConfigRevise, cs)
}
