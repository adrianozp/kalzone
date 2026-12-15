package modules

import (
	auditHandler "github.com/adrianozp/kalzone/app/governance/audit/handlers/audit"
	"github.com/adrianozp/kalzone/app/governance/audit/repositories/lookups"
	"github.com/adrianozp/kalzone/app/governance/audit/repositories/mysql"
	"github.com/adrianozp/kalzone/app/governance/audit/usecases/query"
	"github.com/adrianozp/kalzone/app/governance/audit/usecases/record"
	"github.com/adrianozp/kalzone/app/iam/identity/usecases/users"
	"github.com/adrianozp/kalzone/app/services/catalog/usecases/services"
	"github.com/adrianozp/kalzone/pkg/events"
	"go.uber.org/fx"
)

func Audit() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewEventRepository, record.NewRecordUsecase, query.NewQueryUsecase,
			lookups.NewResolver, auditHandler.NewAuditHandler,
			fx.Annotate(func(u record.RecordUsecase) events.Subscriber { return u }, fx.ResultTags(`group:"subscribers"`)),
		),
		auditInjections(),
		fx.Invoke(auditHandler.RegisterAuditRoutes),
	)
}

func auditInjections() fx.Option {
	return fx.Provide(
		func(r mysql.EventRepository) record.EventStore { return r },
		func(r mysql.EventRepository) query.EventStore { return r },
		func(u services.ServicesUsecase) lookups.ServiceFinder { return u },
		func(u users.UsersUsecase) lookups.UserFinder { return u },
		func(u query.QueryUsecase) auditHandler.Events { return u },
		func(r lookups.Resolver) auditHandler.FilterResolver { return r },
	)
}
