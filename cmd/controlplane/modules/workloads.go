package modules

import (
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/grafana"
	workloadsAgentAPI "github.com/adrianozp/kalzone/app/runtime/workloads/handlers/agentapi"
	workloadsHandler "github.com/adrianozp/kalzone/app/runtime/workloads/handlers/workloads"
	workloadAuthor "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/author"
	workloadCatalog "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/catalog"
	workloadDeploy "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/deploy"
	workloadConfig "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/envconfig"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/metrics"
	workloadsMysql "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/agents"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/platform"
	"github.com/adrianozp/kalzone/app/runtime/workloads/usecases/workloads"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/repositories/mysql"
	"github.com/adrianozp/kalzone/app/services/envconfig/usecases/configs"
	"github.com/adrianozp/kalzone/internal/agentauth"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/sweeper"
	"github.com/adrianozp/kalzone/pkg/config"
	"go.uber.org/fx"
)

func Workloads() fx.Option {
	return fx.Options(
		fx.Provide(
			workloadsMysql.NewWorkloadRepository, workloadsMysql.NewOperationRepository, workloadCatalog.NewLookup, workloadConfig.NewSource,
			workloadDeploy.NewRunning, workloadAuthor.NewNames, agents.NewAgentsUsecase, platform.NewPlatformUsecase, workloads.NewWorkloadsUsecase,
			workloadsHandler.NewRuntimeHandler, workloadsAgentAPI.NewAgentAPIHandler, agentauth.NewGuard,
		),
		workloadAdapterInjections(),
		workloadUsecaseInjections(),
		workloadHandlerInjections(),
		fx.Invoke(workloadsHandler.RegisterRuntimeRoutes, workloadsAgentAPI.RegisterAgentAPIRoutes, startOperationsSweeper),
	)
}

func workloadAdapterInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) workloadCatalog.ServiceFinder { return u },
		func(u configs.ConfigUsecase) workloadConfig.Configs { return u },
		func(r mysql.DeploymentRepository) workloadDeploy.Store { return r },
		func(u users.UsersUsecase) workloadAuthor.Users { return u },
		func(c grafana.Client, cfg config.Config) metrics.Metrics {
			return metrics.New(c, cfg.Grafana.PrometheusUID)
		},
	)
}

func workloadUsecaseInjections() fx.Option {
	return fx.Provide(
		func(r workloadsMysql.WorkloadRepository) agents.Store { return r },
		func(l workloadCatalog.Lookup) agents.ServiceLookup { return l },
		func(r workloadsMysql.WorkloadRepository) platform.Store { return r },
		func(r workloadsMysql.WorkloadRepository) workloads.Store { return r },
		func(l workloadCatalog.Lookup) workloads.ServiceLookup { return l },
		func(m metrics.Metrics) workloads.Meter { return m },
		func(r workloadsMysql.OperationRepository) workloads.Operations { return r },
		func(r workloadDeploy.Running) workloads.Deployments { return r },
		func(s workloadConfig.Source) workloads.Specs { return s },
		func(p authz.Policy) workloads.Authorizer { return p },
		func(b *eventbus.Bus) workloads.Publisher { return b },
		func(n workloadAuthor.Names) workloads.Authors { return n },
	)
}

func workloadHandlerInjections() fx.Option {
	return fx.Provide(
		func(u agents.AgentsUsecase) agentauth.Heartbeat { return u },
		func(u workloads.WorkloadsUsecase) workloadsHandler.Runtime { return u },
		func(u agents.AgentsUsecase) workloadsAgentAPI.Agents { return u },
		func(u platform.PlatformUsecase) workloadsAgentAPI.Platform { return u },
		func(u workloads.WorkloadsUsecase) workloadsAgentAPI.Operations { return u },
	)
}

func startOperationsSweeper(lc fx.Lifecycle, u workloads.WorkloadsUsecase) {
	sweeper.Start(lc, "operations", u)
}
