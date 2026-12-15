package workloads

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/adrianozp/kalzone/pkg/clock"
)

func (u WorkloadsUsecase) FinishOperation(ctx context.Context, agent, id string, failure string) error {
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

func requireClaimedBy(op entities.Operation, agent string) error {
	if op.Status == entities.OperationPending {
		return errNotClaimed
	}
	if op.Status != entities.OperationInProgress {
		return errFinished
	}
	if op.Agent != agent {
		return errNotYours
	}
	return nil
}

func (u WorkloadsUsecase) persistSuccessfulResize(ctx context.Context, op entities.Operation, failure string) error {
	if failure != "" || op.Kind != entities.OperationResize {
		return nil
	}
	return u.persistResize(ctx, op)
}

func finished(op entities.Operation, agent, failure string) entities.Operation {
	now := clock.Now().UTC()
	op.Agent, op.Error, op.FinishedAt = agent, failure, &now
	op.Status = entities.OperationSucceeded
	if failure != "" {
		op.Status = entities.OperationFailed
	}
	return op
}

func (u WorkloadsUsecase) persistResize(ctx context.Context, op entities.Operation) error {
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
