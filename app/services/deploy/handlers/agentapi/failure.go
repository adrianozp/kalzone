package agentapi

import (
	"github.com/adrianozp/kalzone/app/services/deploy/entities"
	"github.com/adrianozp/kalzone/pkg/agentapi"
)

func failureOf(f *agentapi.Failure) *entities.Failure {
	if f == nil {
		return nil
	}
	return &entities.Failure{Class: f.Class, Container: f.Container, ExitCode: f.ExitCode, OOMKilled: f.OOMKilled, HealthLog: f.HealthLog, Logs: f.Logs}
}
