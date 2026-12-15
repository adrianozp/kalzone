package record

import (
	"context"

	"github.com/adrianozp/kalzone/app/governance/audit/entities"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/adrianozp/kalzone/pkg/uuid"
)

type EventStore interface {
	Insert(ctx context.Context, e entities.Event) error
}

type RecordUsecase struct {
	store EventStore
}

func NewRecordUsecase(store EventStore) RecordUsecase {
	return RecordUsecase{store: store}
}

func (u RecordUsecase) Handle(ctx context.Context, e events.Event) error {
	return u.store.Insert(ctx, entities.Event{
		ID: uuid.NewUUID(), At: e.At, ActorID: e.ActorID, ActorLogin: e.ActorLogin, TokenID: e.TokenID, TokenName: e.TokenName, Action: e.Action,
		TargetKind: e.TargetKind, TargetID: e.TargetID, TargetName: e.TargetName,
		ServiceID: e.ServiceID, Environment: e.Environment, Details: e.Details,
	})
}
