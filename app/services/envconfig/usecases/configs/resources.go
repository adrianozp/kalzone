package configs

import (
	"context"
	"fmt"

	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/services/envconfig/entities"
	"github.com/adrianozp/kalzone/pkg/actor"
)

func (u ConfigUsecase) ReviseResources(ctx context.Context, a actor.Actor, serviceSlug, environment string, cpuMillis, memoryMB *int) (entities.Revision, error) {
	t, err := u.resolve(ctx, serviceSlug, environment)
	if err != nil {
		return entities.Revision{}, err
	}
	current, err := u.current(ctx, t)
	if err != nil {
		return entities.Revision{}, err
	}
	next := withResources(current.Next(), cpuMillis, memoryMB)
	next.Message = fmt.Sprintf("resize by %s", a.Login)
	if err := next.Validate(); err != nil {
		return entities.Revision{}, err
	}
	changes := entities.Diff(current, next)
	if len(changes) == 0 {
		return current, nil
	}
	return u.commit(ctx, a, edit{target: t, current: current, action: authz.EditConfig, gate: authz.Open}, next, changes)
}

func withResources(rev entities.Revision, cpuMillis, memoryMB *int) entities.Revision {
	if cpuMillis != nil {
		rev.Spec.CPUMillis = *cpuMillis
	}
	if memoryMB != nil {
		rev.Spec.MemoryMB = *memoryMB
	}
	return rev
}
