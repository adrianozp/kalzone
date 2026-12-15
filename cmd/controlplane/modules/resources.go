package modules

import (
	cronCatalog "github.com/adrianozp/kalzone/app/resources/cron/repositories/catalog"
	"github.com/adrianozp/kalzone/app/resources/cron/usecases/crons"
	"github.com/adrianozp/kalzone/app/resources/database/usecases/databases"
	"github.com/adrianozp/kalzone/app/resources/overview/entities"
	resourcesHandler "github.com/adrianozp/kalzone/app/resources/overview/handlers/resources"
	resourcesCron "github.com/adrianozp/kalzone/app/resources/overview/repositories/cron"
	resourcesDatabase "github.com/adrianozp/kalzone/app/resources/overview/repositories/database"
	resourcesQueue "github.com/adrianozp/kalzone/app/resources/overview/repositories/queue"
	"github.com/adrianozp/kalzone/app/resources/overview/usecases/resources"
	queueCatalog "github.com/adrianozp/kalzone/app/resources/queue/repositories/catalog"
	"github.com/adrianozp/kalzone/app/resources/queue/usecases/queues"
	"go.uber.org/fx"
)

func Resources() fx.Option {
	return fx.Options(
		fx.Provide(
			resourcesQueue.NewSource, resourcesDatabase.NewSource, resourcesCron.NewSource, resources.NewResourcesUsecase, resourcesHandler.NewResourcesHandler,
			func(q resourcesQueue.Source, d resourcesDatabase.Source, c resourcesCron.Source) resources.Sources {
				return resources.Sources{entities.KindQueue: q, entities.KindDatabase: d, entities.KindCron: c}
			},
			func(u crons.CronsUsecase) resourcesCron.Crons { return u },
			func(l cronCatalog.Lookup) resourcesCron.ServiceNames { return l },
			func(u databases.DatabasesUsecase) resourcesDatabase.Databases { return u },
			func(u queues.QueuesUsecase) resourcesQueue.Queues { return u },
			func(l queueCatalog.Lookup) resourcesQueue.ServiceNames { return l },
			func(u resources.ResourcesUsecase) resourcesHandler.Resources { return u },
		),
		fx.Invoke(resourcesHandler.RegisterResourcesRoutes),
	)
}
