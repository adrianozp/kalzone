package actor_test

import (
	"testing"

	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/stretchr/testify/require"
)

func Test_Sees_APersonOnlyTheServicesTheyHaveARoleOn(t *testing.T) {
	ana := actor.Actor{UserID: "u1", Services: []string{"s1"}}

	require.True(t, ana.Sees("s1"))
	require.False(t, ana.Sees("s2"))
}

func Test_Sees_NewcomerNothing(t *testing.T) {
	require.False(t, actor.Actor{UserID: "u1"}.Sees("s1"))
}

func Test_Sees_AdminAndSystemEverything(t *testing.T) {
	require.True(t, actor.Actor{UserID: "u1", Admin: true}.Sees("s2"))
	require.True(t, actor.Actor{Login: "auto-deploy"}.Sees("s2"))
}

func Test_Sees_ATokenSeesWhatItsOwnerSees(t *testing.T) {
	ana := actor.Actor{UserID: "u1", Services: []string{"s1", "s2"}, Token: actor.Token{ID: "k1"}}

	services, all := ana.ServiceScope()

	require.True(t, ana.Sees("s2"))
	require.False(t, ana.Sees("s3"))
	require.Equal(t, []string{"s1", "s2"}, services)
	require.False(t, all)
}

func Test_ServiceScope_AdminSeesAllServices(t *testing.T) {
	_, session := actor.Actor{UserID: "u1", Admin: true}.ServiceScope()
	_, token := actor.Actor{UserID: "u1", Admin: true, Token: actor.Token{ID: "k1"}}.ServiceScope()

	require.True(t, session)
	require.True(t, token)
}
