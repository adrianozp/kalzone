package record_test

import (
	"context"
	"testing"
	"time"

	"github.com/adrianozp/kalzone/app/governance/audit/entities"
	"github.com/adrianozp/kalzone/app/governance/audit/usecases/record"
	"github.com/adrianozp/kalzone/pkg/events"
	"github.com/stretchr/testify/require"
)

type store struct{ got []entities.Event }

func (s *store) Insert(_ context.Context, e entities.Event) error {
	s.got = append(s.got, e)
	return nil
}

func Test_Handle_RecordsTheEventWithAnID(t *testing.T) {
	s := &store{}
	at := time.Date(2026, 10, 7, 0, 0, 0, 0, time.UTC)

	err := record.NewRecordUsecase(s).Handle(context.Background(), events.Event{
		At: at, ActorID: "u1", ActorLogin: "ana", TokenID: "tok", TokenName: "agent", Action: "service.created",
		TargetKind: "service", TargetID: "s1", TargetName: "api", ServiceID: "s1", Environment: "dev",
	})

	require.NoError(t, err)
	require.NotEmpty(t, s.got[0].ID)
	require.Equal(t, at, s.got[0].At)
	require.Equal(t, "s1", s.got[0].ServiceID)
	require.Equal(t, "api", s.got[0].TargetName)
	require.Equal(t, "tok", s.got[0].TokenID)
	require.Equal(t, "agent", s.got[0].TokenName)
}
