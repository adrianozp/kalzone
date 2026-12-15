package fakestore

import (
	"context"
	"time"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/adrianozp/kalzone/pkg/clock"
)

func (s *Store) CreateOperation(_ context.Context, o entities.Operation) error {
	s.Operations[o.ID] = o
	return nil
}

func (s *Store) GetOperation(_ context.Context, id string) (entities.Operation, error) {
	o, ok := s.Operations[id]
	if !ok {
		return entities.Operation{}, apperror.NotFound("operation not found")
	}
	return o, nil
}

func (s *Store) TransitionOperation(_ context.Context, o entities.Operation, from entities.OperationStatus) error {
	if s.Operations[o.ID].Status != from {
		return apperror.Conflict("changed")
	}
	s.Operations[o.ID] = o
	return nil
}

func (s *Store) ExpirePendingOperations(_ context.Context, before time.Time) (int, error) {
	return s.expireOperations(entities.OperationPending, before, "no agent picked it up"), nil
}

func (s *Store) ExpireInProgressOperations(_ context.Context, before time.Time) (int, error) {
	return s.expireOperations(entities.OperationInProgress, before, "the agent did not report back"), nil
}

func (s *Store) expireOperations(status entities.OperationStatus, before time.Time, reason string) int {
	expired := 0
	for id, o := range s.Operations {
		if o.Status == status && o.CreatedAt.Before(before) {
			finished := clock.Now().UTC()
			o.Status, o.Error, o.FinishedAt = entities.OperationFailed, reason, &finished
			s.Operations[id] = o
			expired++
		}
	}
	return expired
}

func (s *Store) OldestPendingOperation(context.Context) (entities.Operation, bool, error) {
	var oldest entities.Operation
	found := false
	for _, o := range s.Operations {
		if o.Status == entities.OperationPending && (!found || o.CreatedAt.Before(oldest.CreatedAt)) {
			oldest, found = o, true
		}
	}
	return oldest, found, nil
}

func (s *Store) ActiveResizes(context.Context) ([]entities.Operation, error) {
	active := []entities.Operation{}
	for _, o := range s.Operations {
		running := o.Status == entities.OperationPending || o.Status == entities.OperationInProgress
		if running && o.Kind == entities.OperationResize {
			active = append(active, o)
		}
	}
	return active, nil
}
