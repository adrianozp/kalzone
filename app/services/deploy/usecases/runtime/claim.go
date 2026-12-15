package runtime

import (
	"context"
	"errors"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
)

func (u RuntimeUsecase) ClaimOperation(ctx context.Context, agent string) (workloads.Operation, bool, error) {
	for attempt := 0; attempt < claimAttempts; attempt++ {
		op, found, err := u.operations.OldestPendingOperation(ctx)
		if err != nil || !found {
			return workloads.Operation{}, false, err
		}
		claimed, taken, err := u.takeOperation(ctx, agent, op)
		if err != nil || taken {
			return claimed, taken, err
		}
	}
	return workloads.Operation{}, false, nil
}

func (u RuntimeUsecase) takeOperation(ctx context.Context, agent string, op workloads.Operation) (workloads.Operation, bool, error) {
	op.Status, op.Agent = workloads.OperationInProgress, agent
	err := u.operations.TransitionOperation(ctx, op, workloads.OperationPending)
	if errors.Is(err, apperror.Conflict("")) {
		return workloads.Operation{}, false, nil
	}
	return op, err == nil, err
}
