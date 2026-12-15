package modules

import (
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/credentials"
	"github.com/adrianozp/kalzone/app/runtime/observe/repositories/grafana"
	deployAuthor "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/author"
	"github.com/adrianozp/kalzone/app/runtime/workloads/repositories/metrics"
	workloadsMysql "github.com/adrianozp/kalzone/app/runtime/workloads/repositories/mysql"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/handlers/agentapi"
	deploymentsHandler "github.com/adrianozp/kalzone/app/services/deploy/handlers/deployments"
	runtimeHandler "github.com/adrianozp/kalzone/app/services/deploy/handlers/runtime"
	deployCatalog "github.com/adrianozp/kalzone/app/services/deploy/repositories/catalog"
	deployChangelog "github.com/adrianozp/kalzone/app/services/deploy/repositories/changelog"
	deployDatabase "github.com/adrianozp/kalzone/app/services/deploy/repositories/database"
	deployConfig "github.com/adrianozp/kalzone/app/services/deploy/repositories/envconfig"
	"github.com/adrianozp/kalzone/app/services/deploy/repositories/mysql"
	deployQueue "github.com/adrianozp/kalzone/app/services/deploy/repositories/queue"
	deployRelease "github.com/adrianozp/kalzone/app/services/deploy/repositories/release"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/agents"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/announce"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/autodeploy"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/deployments"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/platform"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/runtime"
	"github.com/adrianozp/kalzone/app/services/envconfig/usecases/configs"
	"github.com/adrianozp/kalzone/app/services/release/usecases/changelogs"
	"github.com/adrianozp/kalzone/app/services/release/usecases/releases"
	"github.com/adrianozp/kalzone/internal/discord"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/sweeper"
	"github.com/adrianozp/kalzone/pkg/config"
	"github.com/adrianozp/kalzone/pkg/events"
	"go.uber.org/fx"
)

type deployWorkloadStore struct {
	mysql.DeploymentRepository
	workloadsMysql.WorkloadRepository
}

func Deploy() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewDeploymentRepository, workloadsMysql.NewWorkloadRepository, workloadsMysql.NewOperationRepository, deployAuthor.NewNames, deployCatalog.NewLookup, deployRelease.NewLookup, deployConfig.NewSource, deployChangelog.NewShipments,
			deployments.NewDeploymentsUsecase, agents.NewAgentsUsecase,
			deploymentsHandler.NewDeploymentsHandler, agentapi.NewAgentAPIHandler,
			runtime.NewRuntimeUsecase, runtimeHandler.NewRuntimeHandler, autodeploy.NewAutoDeployUsecase, platform.NewPlatformUsecase,
			announce.NewAnnounceUsecase,
		),
		deployAdapterInjections(),
		deployUsecaseInjections(),
		deployRuntimeInjections(),
		runtimeOperationInjections(),
		shipmentInjections(),
		fx.Invoke(deploymentsHandler.RegisterDeploymentsRoutes, agentapi.RegisterAgentAPIRoutes, runtimeHandler.RegisterRuntimeRoutes, startDeploySweeper, startOperationsSweeper, subscribeAutoDeploy),
	)
}

func deployAdapterInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) deployCatalog.ServiceFinder { return u },
		func(u environments.EnvironmentsUsecase) deployCatalog.EnvironmentFinder { return u },
		func(u releases.ReleasesUsecase) deployRelease.ReleaseFinder { return u },
		func(u configs.ConfigUsecase) deployConfig.Configs { return u },
		func(u credentials.CredentialsUsecase) deployQueue.Credentials { return u },
		func(u databases.DatabasesUsecase) deployDatabase.Databases { return u },
		func(c deployQueue.Credentials, cfg config.Config) deployQueue.Access {
			return deployQueue.NewAccess(c, cfg.Queues.GatewayURL)
		},
		func(c grafana.Client, cfg config.Config) metrics.Metrics {
			return metrics.New(c, cfg.Grafana.PrometheusUID)
		},
	)
}

func deployUsecaseInjections() fx.Option {
	return fx.Provide(
		func(d mysql.DeploymentRepository, w workloadsMysql.WorkloadRepository) deployments.Store {
			return deployWorkloadStore{d, w}
		},
		func(d mysql.DeploymentRepository, w workloadsMysql.WorkloadRepository) agents.Store {
			return deployWorkloadStore{d, w}
		},
		func(l deployCatalog.Lookup) deployments.ServiceLookup { return l },
		func(l deployCatalog.Lookup) deployments.EnvironmentLookup { return l },
		func(l deployCatalog.Lookup) agents.ServiceLookup { return l },
		func(l deployRelease.Lookup) deployments.ReleaseLookup { return l },
		func(s deployConfig.Source) deployments.ConfigSource { return s },
		func(s deployConfig.Source) agents.ConfigResolver { return s },
		func(a deployQueue.Access) agents.QueueAccess { return a },
		deployDatabase.NewAccess,
		func(a deployDatabase.Access) agents.DatabaseAccess { return a },
		func(p authz.Policy) deployments.Authorizer { return p },
		func(b *eventbus.Bus) deployments.Publisher { return b },
		func(b *eventbus.Bus) agents.Publisher { return b },
		func(u deployments.DeploymentsUsecase) deploymentsHandler.Deployments { return u },
		func(u agents.AgentsUsecase) agentapi.Agents { return u },
		func(u runtime.RuntimeUsecase) agentapi.Operations { return u },
	)
}

func deployRuntimeInjections() fx.Option {
	return fx.Provide(
		func(r workloadsMysql.WorkloadRepository) runtime.Store { return r },
		func(r workloadsMysql.WorkloadRepository) platform.Store { return r },
		func(l deployCatalog.Lookup) runtime.ServiceLookup { return l },
		func(m metrics.Metrics) runtime.Meter { return m },
		func(u runtime.RuntimeUsecase) runtimeHandler.Runtime { return u },
		func(l deployCatalog.Lookup) autodeploy.ServiceLookup { return l },
		func(u deployments.DeploymentsUsecase) autodeploy.Deployer { return u },
		func(n discord.Notifier) announce.Notifier { return n },
		fx.Annotate(func(u announce.AnnounceUsecase) events.Subscriber { return u }, fx.ResultTags(`group:"subscribers"`)),
	)
}

func runtimeOperationInjections() fx.Option {
	return fx.Provide(
		func(r workloadsMysql.OperationRepository) runtime.Operations { return r },
		func(r mysql.DeploymentRepository) runtime.Deployments { return r },
		func(s deployConfig.Source) runtime.Specs { return s },
		func(p authz.Policy) runtime.Authorizer { return p },
		func(b *eventbus.Bus) runtime.Publisher { return b },
		func(n deployAuthor.Names) runtime.Authors { return n },
		func(u users.UsersUsecase) deployAuthor.Users { return u },
	)
}

func subscribeAutoDeploy(b *eventbus.Bus, u autodeploy.AutoDeployUsecase) {
	b.Subscribe(u)
}

func startDeploySweeper(lc fx.Lifecycle, u agents.AgentsUsecase) {
	sweeper.Start(lc, "deploy", u)
}

func startOperationsSweeper(lc fx.Lifecycle, u runtime.RuntimeUsecase) {
	sweeper.Start(lc, "operations", u)
}

func shipmentInjections() fx.Option {
	return fx.Provide(
		func(u changelogs.ChangelogsUsecase) deployChangelog.Between { return u },
		func(s deployChangelog.Shipments) deployments.Shipments { return s },
	)
}
