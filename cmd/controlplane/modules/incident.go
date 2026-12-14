package modules

import (
	"github.com/adrianozp/kalzone/app/authz"
	"github.com/adrianozp/kalzone/app/catalog/usecases/environments"
	"github.com/adrianozp/kalzone/app/catalog/usecases/services"
	incidentsHandler "github.com/adrianozp/kalzone/app/incident/handlers/incidents"
	incidentCatalog "github.com/adrianozp/kalzone/app/incident/repositories/catalog"
	incidentMysql "github.com/adrianozp/kalzone/app/incident/repositories/mysql"
	"github.com/adrianozp/kalzone/app/incident/usecases/incidents"
	"github.com/adrianozp/kalzone/internal/eventbus"
	"go.uber.org/fx"
)

func Incident() fx.Option {
	return fx.Options(
		fx.Provide(
			incidentMysql.NewIncidentRepository, incidentCatalog.NewLookup,
			incidents.NewIncidentsUsecase, incidentsHandler.NewIncidentsHandler,
		),
		incidentAdapterInjections(),
		incidentUsecaseInjections(),
		fx.Invoke(incidentsHandler.RegisterIncidentsRoutes),
	)
}

func incidentAdapterInjections() fx.Option {
	return fx.Provide(
		func(u services.ServicesUsecase) incidentCatalog.ServiceFinder { return u },
		func(u environments.EnvironmentsUsecase) incidentCatalog.EnvironmentFinder { return u },
		func(l incidentCatalog.Lookup) incidentsHandler.ServiceNames { return l },
	)
}

func incidentUsecaseInjections() fx.Option {
	return fx.Provide(
		func(r incidentMysql.IncidentRepository) incidents.Store { return r },
		func(l incidentCatalog.Lookup) incidents.Catalog { return l },
		func(p authz.Policy) incidents.Authorizer { return p },
		func(b *eventbus.Bus) incidents.Publisher { return b },
		func(u incidents.IncidentsUsecase) incidentsHandler.Incidents { return u },
	)
}
