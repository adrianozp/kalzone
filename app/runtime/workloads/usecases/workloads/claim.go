package workloads

import (
	"context"
	"errors"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

func (u WorkloadsUsecase) ClaimOperation(ctx context.Context, agent string) (entities.Operation, bool, error) {
	for attempt := 0; attempt < claimAttempts; attempt++ {
		op, found, err := u.operations.OldestPendingOperation(ctx)
		if err != nil || !found {
			return entities.Operation{}, false, err
		}
		claimed, taken, err := u.takeOperation(ctx, agent, op)
		if err != nil || taken {
			return claimed, taken, err
		}
	}
	return entities.Operation{}, false, nil
}

func (u WorkloadsUsecase) takeOperation(ctx context.Context, agent string, op entities.Operation) (entities.Operation, bool, error) {
	op.Status, op.Agent = entities.OperationInProgress, agent
	err := u.operations.TransitionOperation(ctx, op, entities.OperationPending)
	if errors.Is(err, apperror.Conflict("")) {
		return entities.Operation{}, false, nil
	}
	return op, err == nil, err
}
