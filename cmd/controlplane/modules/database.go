package modules

import (
	"context"

	"github.com/adrianozp/kalzone/app/iam/authz"
	databasesHandler "github.com/adrianozp/kalzone/app/resources/database/handlers/databases"
	databaseCatalog "github.com/adrianozp/kalzone/app/resources/database/repositories/catalog"
	databaseDeploy "github.com/adrianozp/kalzone/app/resources/database/repositories/deploy"
	databaseMysql "github.com/adrianozp/kalzone/app/resources/database/repositories/mysql"
	"github.com/adrianozp/kalzone/app/resources/database/repositories/provisioner"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/app/services/deploy/repositories/mysql"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"github.com/adrianozp/kalzone/internal/secretbox"
	"github.com/adrianozp/kalzone/pkg/config"
	"go.uber.org/fx"
)

func Database() fx.Option {
	return fx.Options(
		fx.Provide(
			databaseMysql.NewDatabaseRepository, provisioner.New, databaseCatalog.NewLookup,
			databaseDeploy.NewRunning, databases.NewDatabasesUsecase, databasesHandler.NewDatabasesHandler, databaseEndpoint,
		),
		databaseAdapterInjections(),
		databaseUsecaseInjections(),
		fx.Invoke(closeProvisioner, databasesHandler.RegisterDatabasesRoutes),
	)
}

func databaseAdapterInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) databaseCatalog.ServiceFinder { return u },
		func(u environments.EnvironmentsUsecase) databaseCatalog.ProtectionReader { return u },
		func(r mysql.DeploymentRepository) databaseDeploy.Deployments { return r },
	)
}

func databaseUsecaseInjections() fx.Option {
	return fx.Provide(
		func(r databaseMysql.DatabaseRepository) databases.Store { return r },
		func(p *provisioner.Provisioner) databases.Provisioner { return p },
		func(l databaseCatalog.Lookup) databases.Catalog { return l },
		func(r databaseDeploy.Running) databases.Running { return r },
		func(b *secretbox.Box) databases.Sealer { return b },
		func(p authz.Policy) databases.Authorizer { return p },
		func(b *eventbus.Bus) databases.Publisher { return b },
		func(u databases.DatabasesUsecase) databasesHandler.Databases { return u },
	)
}

func databaseEndpoint(cfg config.Config) databases.Endpoint {
	return databases.Endpoint{Host: cfg.Databases.Host, Port: cfg.Databases.Port}
}

func closeProvisioner(lc fx.Lifecycle, p *provisioner.Provisioner) {
	lc.Append(fx.Hook{OnStop: func(context.Context) error { return p.Close() }})
}
