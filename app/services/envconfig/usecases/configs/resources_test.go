package configs_test

import (
	"testing"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/stretchr/testify/require"
)

func intp(v int) *int { return &v }

func Test_ReviseResources_WritesARevisionNamingTheActor(t *testing.T) {
	f := newFixture(t)
	_, err := f.usecase.Revise(ctx, ana, "api", "dev", entities.ChangeSet{SetEnv: map[string]string{"A": "1"}})
	require.NoError(t, err)
	f.checks.gate = authz.NeedsApproval

	rev, err := f.usecase.ReviseResources(ctx, ana, "api", "dev", nil, intp(512))

	require.NoError(t, err)
	require.Equal(t, 512, rev.Spec.MemoryMB)
	require.Equal(t, "resize by ana", rev.Message)
	require.Equal(t, "ana", rev.AuthorID)
	require.Equal(t, map[string]string{"A": "1"}, rev.Env)
}

func Test_ReviseResources_SkipsTheGateAndRejectsInvalidSpecs(t *testing.T) {
	f := newFixture(t)
	f.checks.denyEnv = "dev"

	_, invalid := f.usecase.ReviseResources(ctx, ana, "api", "dev", nil, intp(8))

	require.Error(t, invalid)
	require.Empty(t, f.checks.actions)
	require.Empty(t, f.store.revisions)
}

func Test_ReviseResources_UnchangedValuesWriteNothing(t *testing.T) {
	f := newFixture(t)

	_, err := f.usecase.ReviseResources(ctx, ana, "api", "dev", nil, intp(entities.DefaultSpec().MemoryMB))

	require.NoError(t, err)
	require.Empty(t, f.store.revisions)
}
