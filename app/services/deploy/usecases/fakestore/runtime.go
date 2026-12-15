package fakestore

import (
	"context"

	workloads "github.com/adrianozp/kalzone/app/runtime/workloads/entities"
)

func (s *Store) SaveRuntime(_ context.Context, statuses []workloads.RuntimeStatus) error {
	for _, status := range statuses {
		s.Runtimes[status.ServiceID+"/"+status.Environment] = status
	}
	return nil
}

func (s *Store) Runtime(_ context.Context, serviceID, environment string) (workloads.RuntimeStatus, bool, error) {
	status, found := s.Runtimes[serviceID+"/"+environment]
	return status, found, nil
}

func (s *Store) DeleteStatuses(_ context.Context, serviceID string) error {
	for key, status := range s.Runtimes {
		if status.ServiceID == serviceID {
			delete(s.Runtimes, key)
		}
	}
	return nil
}

func (s *Store) SavePlatform(_ context.Context, c workloads.PlatformComponent) error {
	s.Platforms[c.Name] = c
	return nil
}

func (s *Store) Platform(_ context.Context, name string) (workloads.PlatformComponent, bool, error) {
	c, found := s.Platforms[name]
	return c, found, nil
}
