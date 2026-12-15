package envconfig_test

import (
	"context"
	"testing"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/envconfig"
	config "github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
	"github.com/stretchr/testify/require"
)

type configs struct {
	current config.Revision
	revised []string
}

func (c *configs) Current(context.Context, string, string) (config.Revision, error) {
	return c.current, nil
}

func (c *configs) ReviseResources(_ context.Context, a actor.Actor, slug, env string, _, _ *int) (config.Revision, error) {
	c.revised = append(c.revised, a.Login+" "+slug+"/"+env)
	return config.Revision{}, nil
}

func Test_CurrentSpec_TakesLimits(t *testing.T) {
	source := envconfig.NewSource(&configs{current: config.Revision{Spec: config.Spec{MemoryMB: 256, CPUMillis: 500, Port: 8080}}})
	spec, err := source.CurrentSpec(context.Background(), "api", "dev")
	require.NoError(t, err)
	require.Equal(t, entities.Spec{MemoryMB: 256, CPUMillis: 500}, spec)
}

func Test_ReviseResources_PassesThrough(t *testing.T) {
	c := &configs{}
	cpu := 500
	require.NoError(t, envconfig.NewSource(c).ReviseResources(context.Background(), actor.Actor{Login: "ana"}, "api", "dev", &cpu, nil))
	require.Equal(t, []string{"ana api/dev"}, c.revised)
}
