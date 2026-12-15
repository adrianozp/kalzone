package modules

import (
	"github.com/adrianozp/kalzone/app/iam/authz"
	cronsHandler "github.com/adrianozp/kalzone/app/resources/cron/handlers/crons"
	"github.com/adrianozp/kalzone/app/resources/cron/handlers/queuedfeed"
	cronCatalog "github.com/adrianozp/kalzone/app/resources/cron/repositories/catalog"
	cronMysql "github.com/adrianozp/kalzone/app/resources/cron/repositories/mysql"
	"github.com/adrianozp/kalzone/app/resources/cron/repositories/signing"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/crons"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/executor"
	queueConfig "github.com/adrianozp/kalzone/app/resources/queue/repositories/envconfig"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/credentials"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"go.uber.org/fx"
)

func Cron() fx.Option {
	return fx.Options(
		fx.Provide(
			cronMysql.NewCronRepository, cronCatalog.NewLookup, signing.NewKeys,
			crons.NewCronsUsecase, executor.NewExecutorUsecase, cronsHandler.NewCronsHandler, queuedfeed.NewFeed,
		),
		cronAdapterInjections(),
		cronUsecaseInjections(),
		fx.Invoke(cronsHandler.RegisterCronsRoutes),
	)
}

func cronAdapterInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) cronCatalog.ServiceFinder { return u },
		func(u environments.EnvironmentsUsecase) cronCatalog.EnvironmentFinder { return u },
		func(u credentials.CredentialsUsecase) signing.Credentials { return u },
		func(l cronCatalog.Lookup) cronsHandler.ServiceNames { return l },
	)
}

func cronUsecaseInjections() fx.Option {
	return fx.Provide(
		func(r cronMysql.CronRepository) crons.Store { return r },
		func(r cronMysql.CronRepository) executor.Source { return r },
		func(l cronCatalog.Lookup) crons.Catalog { return l },
		func(l cronCatalog.Lookup) executor.ServiceLookup { return l },
		func(p queueConfig.Ports) executor.PortLookup { return p },
		func(k signing.Keys) executor.Credentials { return k },
		func(p authz.Policy) crons.Authorizer { return p },
		func(b *eventbus.Bus) crons.Publisher { return b },
		func(u crons.CronsUsecase) cronsHandler.Crons { return u },
		func(u executor.ExecutorUsecase) queuedfeed.Executor { return u },
	)
}
