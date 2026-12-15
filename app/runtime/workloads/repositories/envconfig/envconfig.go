package envconfig

import (
	"context"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
	config "github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

type Configs interface {
	Current(ctx context.Context, serviceSlug, environment string) (config.Revision, error)
	ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) (config.Revision, error)
}

type Source struct {
	configs Configs
}

func NewSource(configs Configs) Source {
	return Source{configs: configs}
}

func (s Source) CurrentSpec(ctx context.Context, serviceSlug, environment string) (entities.Spec, error) {
	rev, err := s.configs.Current(ctx, serviceSlug, environment)
	return entities.Spec{MemoryMB: rev.Spec.MemoryMB, CPUMillis: rev.Spec.CPUMillis}, err
}

func (s Source) ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) error {
	_, err := s.configs.ReviseResources(ctx, a, serviceSlug, environment, cpuMillis, memoryMB)
	return err
}
