package mysql_test

import (
	"testing"
	"time"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/testdb"
	"github.com/adrianozp/kalzone/pkg/apperror"
	"github.com/stretchr/testify/require"
)

func operation(id string, at time.Time) workloads.Operation {
	return workloads.Operation{
		ID: id, ServiceID: "s", Environment: "dev", Workload: "shop-dev", Kind: workloads.OperationRestart,
		Status: workloads.OperationPending, ActorID: "u", TokenID: "t", CreatedAt: at,
	}
}

func Test_OperationRoundTripsItsFields(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	cpu, mem := 500, 256
	op := operation("o1", time.Now().UTC().Truncate(time.Millisecond))
	op.Kind, op.CPUMillis, op.MemoryMB = workloads.OperationResize, &cpu, &mem

	require.NoError(t, repo.CreateOperation(ctx, op))
	got, err := repo.GetOperation(ctx, "o1")

	require.NoError(t, err)
	require.Equal(t, op.Workload, got.Workload)
	require.Equal(t, workloads.OperationResize, got.Kind)
	require.Equal(t, 500, *got.CPUMillis)
	require.Equal(t, 256, *got.MemoryMB)
	require.Equal(t, workloads.OperationPending, got.Status)
	require.Nil(t, got.FinishedAt)
}

func Test_GetOperationMissingIsNotFound(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))

	_, err := repo.GetOperation(ctx, "nope")

	require.ErrorIs(t, err, apperror.NotFound(""))
}

func Test_OldestPendingOperationFollowsCreationOrder(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	now := time.Now().UTC()
	done := operation("o0", now.Add(-3*time.Minute))
	done.Status = workloads.OperationSucceeded
	for _, o := range []workloads.Operation{operation("o2", now.Add(-time.Minute)), operation("o1", now.Add(-2*time.Minute)), done} {
		require.NoError(t, repo.CreateOperation(ctx, o))
	}

	got, found, err := repo.OldestPendingOperation(ctx)

	require.NoError(t, err)
	require.True(t, found)
	require.Equal(t, "o1", got.ID)
}

func Test_OldestPendingOperationReportsNoneFound(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))

	_, found, err := repo.OldestPendingOperation(ctx)

	require.NoError(t, err)
	require.False(t, found)
}

func Test_TransitionOperationIsACompareAndSet(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	op := operation("o1", time.Now().UTC())
	require.NoError(t, repo.CreateOperation(ctx, op))
	op.Status, op.Agent = workloads.OperationInProgress, "host-1"

	require.NoError(t, repo.TransitionOperation(ctx, op, workloads.OperationPending))
	err := repo.TransitionOperation(ctx, op, workloads.OperationPending)
	got, getErr := repo.GetOperation(ctx, "o1")

	require.ErrorIs(t, err, apperror.Conflict(""))
	require.NoError(t, getErr)
	require.Equal(t, workloads.OperationInProgress, got.Status)
	require.Equal(t, "host-1", got.Agent)
}

func Test_ExpirePendingOperationsFailsOnlyOldPendingOnes(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	now := time.Now().UTC()
	running := operation("running", now.Add(-time.Hour))
	running.Status = workloads.OperationInProgress
	for _, o := range []workloads.Operation{operation("old", now.Add(-time.Hour)), operation("fresh", now), running} {
		require.NoError(t, repo.CreateOperation(ctx, o))
	}

	expired, err := repo.ExpirePendingOperations(ctx, now.Add(-time.Minute))
	old, _ := repo.GetOperation(ctx, "old")
	fresh, _ := repo.GetOperation(ctx, "fresh")
	still, _ := repo.GetOperation(ctx, "running")

	require.NoError(t, err)
	require.Equal(t, 1, expired)
	require.Equal(t, workloads.OperationFailed, old.Status)
	require.Equal(t, "no agent picked it up", old.Error)
	require.NotNil(t, old.FinishedAt)
	require.Equal(t, workloads.OperationPending, fresh.Status)
	require.Equal(t, workloads.OperationInProgress, still.Status)
}

func Test_ExpireInProgressOperationsFailsOnlyOldRunningOnes(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	now := time.Now().UTC()
	oldRunning, freshRunning := operation("old", now.Add(-time.Hour)), operation("fresh", now)
	oldRunning.Status, freshRunning.Status = workloads.OperationInProgress, workloads.OperationInProgress
	for _, o := range []workloads.Operation{oldRunning, freshRunning, operation("pending", now.Add(-time.Hour))} {
		require.NoError(t, repo.CreateOperation(ctx, o))
	}

	expired, err := repo.ExpireInProgressOperations(ctx, now.Add(-time.Minute))
	old, _ := repo.GetOperation(ctx, "old")
	fresh, _ := repo.GetOperation(ctx, "fresh")
	waiting, _ := repo.GetOperation(ctx, "pending")

	require.NoError(t, err)
	require.Equal(t, 1, expired)
	require.Equal(t, workloads.OperationFailed, old.Status)
	require.Equal(t, "the agent did not report back", old.Error)
	require.NotNil(t, old.FinishedAt)
	require.Equal(t, workloads.OperationInProgress, fresh.Status)
	require.Equal(t, workloads.OperationPending, waiting.Status)
}

func Test_ActiveResizesListsPendingAndRunningResizesOnly(t *testing.T) {
	repo := mysql.NewOperationRepository(testdb.Open(t))
	now := time.Now().UTC()
	pending, running, restart, done := operation("p", now), operation("r", now), operation("x", now), operation("d", now)
	pending.Kind, running.Kind, done.Kind = workloads.OperationResize, workloads.OperationResize, workloads.OperationResize
	running.Status, done.Status = workloads.OperationInProgress, workloads.OperationSucceeded
	for _, o := range []workloads.Operation{pending, running, restart, done} {
		require.NoError(t, repo.CreateOperation(ctx, o))
	}

	active, err := repo.ActiveResizes(ctx)

	require.NoError(t, err)
	require.Len(t, active, 2)
}
