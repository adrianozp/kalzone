package fakestore

import (
	"context"
	"slices"
	"sort"

	"github.com/adrianozp/kalzone/app/runtime/workloads/entities"
)

type Deployment struct {
	ServiceID   string
	Environment string
	Removal     bool
	Active      bool
}

type Store struct {
	Seen        map[string]entities.Agent
	Runtimes    map[string]entities.RuntimeStatus
	Platforms   map[string]entities.PlatformComponent
	Operations  map[string]entities.Operation
	Deployments map[string]Deployment
}

func New() *Store {
	return &Store{
		Seen: map[string]entities.Agent{}, Runtimes: map[string]entities.RuntimeStatus{}, Platforms: map[string]entities.PlatformComponent{},
		Operations: map[string]entities.Operation{}, Deployments: map[string]Deployment{},
	}
}

func (s *Store) TouchAgent(_ context.Context, a entities.Agent) error {
	s.Seen[a.Name] = a
	return nil
}

func (s *Store) Agents(context.Context) ([]entities.Agent, error) {
	agents := []entities.Agent{}
	for _, a := range s.Seen {
		agents = append(agents, a)
	}
	sort.Slice(agents, func(i, j int) bool { return agents[i].Name < agents[j].Name })
	return agents, nil
}

func (s *Store) Live(_ context.Context, serviceID, environment string) (entities.LiveDeployment, bool, error) {
	live := s.matching(func(d Deployment) bool { return !d.Active && d.ServiceID == serviceID && d.Environment == environment })
	if len(live) == 0 {
		return entities.LiveDeployment{}, false, nil
	}
	return live[len(live)-1], true, nil
}

func (s *Store) Deploying(_ context.Context, serviceID, environment string) (bool, error) {
	active := s.matching(func(d Deployment) bool { return d.Active && d.ServiceID == serviceID && d.Environment == environment })
	return len(active) > 0, nil
}

func (s *Store) AllLive(context.Context) ([]entities.LiveDeployment, error) {
	return s.matching(func(d Deployment) bool { return !d.Active }), nil
}

func (s *Store) matching(keep func(Deployment) bool) []entities.LiveDeployment {
	ids := make([]string, 0, len(s.Deployments))
	for id := range s.Deployments {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	result := []entities.LiveDeployment{}
	for _, id := range ids {
		if d := s.Deployments[id]; keep(d) {
			result = append(result, entities.LiveDeployment{ServiceID: d.ServiceID, Environment: d.Environment, Removal: d.Removal})
		}
	}
	return result
}
