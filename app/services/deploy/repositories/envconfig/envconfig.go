package envconfig

import (
	"context"

	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	envconfig "github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type Configs interface {
	CurrentNumber(ctx context.Context, serviceSlug, environment string) (int, error)
	Resolve(ctx context.Context, serviceID, environment string, number int) (envconfig.Resolved, error)
	Current(ctx context.Context, serviceSlug, environment string) (envconfig.Revision, error)
	ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) (envconfig.Revision, error)
}

type Source struct {
	configs Configs
}

func NewSource(configs Configs) Source {
	return Source{configs: configs}
}

func (s Source) CurrentNumber(ctx context.Context, serviceSlug, environment string) (int, error) {
	return s.configs.CurrentNumber(ctx, serviceSlug, environment)
}

func (s Source) ResolveConfig(ctx context.Context, serviceID, environment string, number int) (entities.ResolvedConfig, error) {
	resolved, err := s.configs.Resolve(ctx, serviceID, environment, number)
	if err != nil {
		return entities.ResolvedConfig{}, err
	}
	spec := resolved.Revision.Spec
	return entities.ResolvedConfig{
		Number: resolved.Revision.Number, Env: resolved.Revision.Env, Secrets: resolved.Secrets,
		Spec: runtimeSpec(spec),
	}, nil
}

func (s Source) CurrentSpec(ctx context.Context, serviceSlug, environment string) (entities.RuntimeSpec, error) {
	rev, err := s.configs.Current(ctx, serviceSlug, environment)
	return runtimeSpec(rev.Spec), err
}

func (s Source) ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) error {
	_, err := s.configs.ReviseResources(ctx, a, serviceSlug, environment, cpuMillis, memoryMB)
	return err
}

func runtimeSpec(spec envconfig.Spec) entities.RuntimeSpec {
	return entities.RuntimeSpec{
		Port: spec.Port, HealthPath: spec.HealthPath, Host: spec.Host, Aliases: spec.Aliases, Internal: spec.Internal, MemoryMB: spec.MemoryMB,
		CPUMillis: spec.CPUMillis, Replicas: spec.Replicas, Command: spec.Command,
	}
}
