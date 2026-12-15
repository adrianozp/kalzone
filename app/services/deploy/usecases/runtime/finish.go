package runtime

import (
	"context"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
)

func (u RuntimeUsecase) FinishOperation(ctx context.Context, agent, id string, failure string) error {
	op, err := u.operations.GetOperation(ctx, id)
	if err != nil {
		return err
	}
	if err := requireClaimedBy(op, agent); err != nil {
		return err
	}
	if err := u.persistSuccessfulResize(ctx, op, failure); err != nil {
		return err
	}
	return u.operations.TransitionOperation(ctx, finished(op, agent, failure), op.Status)
}

func requireClaimedBy(op workloads.Operation, agent string) error {
	if op.Status == workloads.OperationPending {
		return errNotClaimed
	}
	if op.Status != workloads.OperationInProgress {
		return errFinished
	}
	if op.Agent != agent {
		return errNotYours
	}
	return nil
}

func (u RuntimeUsecase) persistSuccessfulResize(ctx context.Context, op workloads.Operation, failure string) error {
	if failure != "" || op.Kind != workloads.OperationResize {
		return nil
	}
	return u.persistResize(ctx, op)
}

func finished(op workloads.Operation, agent, failure string) workloads.Operation {
	now := clock.Now().UTC()
	op.Agent, op.Error, op.FinishedAt = agent, failure, &now
	op.Status = workloads.OperationSucceeded
	if failure != "" {
		op.Status = workloads.OperationFailed
	}
	return op
}

func (u RuntimeUsecase) persistResize(ctx context.Context, op workloads.Operation) error {
	service, err := u.services.FindServiceByID(ctx, op.ServiceID)
	if err != nil {
		return err
	}
	login, err := u.authors.LoginOf(ctx, op.ActorID)
	if err != nil {
		return err
	}
	author := actor.Actor{UserID: op.ActorID, Login: login, Token: actor.Token{ID: op.TokenID}}
	return u.specs.ReviseResources(ctx, author, service.Slug, op.Environment, op.CPUMillis, op.MemoryMB)
}
