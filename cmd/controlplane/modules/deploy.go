package modules

import (
	"github.com/adrianozp/kalzone/app/iam/authz"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/credentials"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/handlers/agentapi"
	deploymentsHandler "github.com/adrianozp/kalzone/app/services/deploy/handlers/deployments"
	deployCatalog "github.com/adrianozp/kalzone/app/services/deploy/repositories/catalog"
	deployChangelog "github.com/adrianozp/kalzone/app/services/deploy/repositories/changelog"
	deployDatabase "github.com/adrianozp/kalzone/app/services/deploy/repositories/database"
	deployConfig "github.com/adrianozp/kalzone/app/services/deploy/repositories/envconfig"
	"github.com/adrianozp/kalzone/app/services/deploy/repositories/mysql"
	deployQueue "github.com/adrianozp/kalzone/app/services/deploy/repositories/queue"
	deployRelease "github.com/adrianozp/kalzone/app/services/deploy/repositories/release"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/announce"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/autodeploy"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/deployments"
	"github.com/adrianozp/kalzone/app/services/deploy/usecases/execution"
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

func Deploy() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewDeploymentRepository, deployCatalog.NewLookup, deployRelease.NewLookup, deployConfig.NewSource, deployChangelog.NewShipments,
			deployments.NewDeploymentsUsecase, execution.NewExecutionUsecase, deploymentsHandler.NewDeploymentsHandler, agentapi.NewAgentAPIHandler,
			autodeploy.NewAutoDeployUsecase, announce.NewAnnounceUsecase,
		),
		deployAdapterInjections(),
		deployUsecaseInjections(),
		deployEventInjections(),
		shipmentInjections(),
		fx.Invoke(deploymentsHandler.RegisterDeploymentsRoutes, agentapi.RegisterAgentAPIRoutes, startDeploySweeper, subscribeAutoDeploy),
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
	)
}

func deployUsecaseInjections() fx.Option {
	return fx.Provide(
		func(r mysql.DeploymentRepository) deployments.Store { return r },
		func(r mysql.DeploymentRepository) execution.Store { return r },
		func(l deployCatalog.Lookup) deployments.ServiceLookup { return l },
		func(l deployCatalog.Lookup) deployments.EnvironmentLookup { return l },
		func(l deployCatalog.Lookup) execution.ServiceLookup { return l },
		func(l deployRelease.Lookup) deployments.ReleaseLookup { return l },
		func(s deployConfig.Source) deployments.ConfigSource { return s },
		func(s deployConfig.Source) execution.ConfigResolver { return s },
		func(a deployQueue.Access) execution.QueueAccess { return a },
		deployDatabase.NewAccess,
		func(a deployDatabase.Access) execution.DatabaseAccess { return a },
		func(p authz.Policy) deployments.Authorizer { return p },
		func(b *eventbus.Bus) deployments.Publisher { return b },
		func(b *eventbus.Bus) execution.Publisher { return b },
		func(u deployments.DeploymentsUsecase) deploymentsHandler.Deployments { return u },
		func(u execution.ExecutionUsecase) agentapi.Execution { return u },
	)
}

func deployEventInjections() fx.Option {
	return fx.Provide(
		func(l deployCatalog.Lookup) autodeploy.ServiceLookup { return l },
		func(u deployments.DeploymentsUsecase) autodeploy.Deployer { return u },
		func(n discord.Notifier) announce.Notifier { return n },
		fx.Annotate(func(u announce.AnnounceUsecase) events.Subscriber { return u }, fx.ResultTags(`group:"subscribers"`)),
	)
}

func subscribeAutoDeploy(b *eventbus.Bus, u autodeploy.AutoDeployUsecase) {
	b.Subscribe(u)
}

func startDeploySweeper(lc fx.Lifecycle, u execution.ExecutionUsecase) {
	sweeper.Start(lc, "deploy", u)
}

func shipmentInjections() fx.Option {
	return fx.Provide(
		func(u changelogs.ChangelogsUsecase) deployChangelog.Between { return u },
		func(s deployChangelog.Shipments) deployments.Shipments { return s },
	)
}
