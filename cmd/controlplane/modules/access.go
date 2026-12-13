package modules

import (
	membersHandler "github.com/klzn-labs/kalzone/app/access/handlers/members"
	accessCatalog "github.com/klzn-labs/kalzone/app/access/repositories/catalog"
	"github.com/klzn-labs/kalzone/app/access/repositories/mysql"
	"github.com/klzn-labs/kalzone/app/access/repositories/users"
	"github.com/klzn-labs/kalzone/app/access/usecases/members"
	"github.com/klzn-labs/kalzone/app/access/usecases/source"
	"github.com/klzn-labs/kalzone/app/authz"
	"github.com/klzn-labs/kalzone/app/catalog/usecases/services"
	identityUsers "github.com/klzn-labs/kalzone/app/identity/usecases/users"
	"github.com/klzn-labs/kalzone/internal/eventbus"
	"go.uber.org/fx"
)

func Access() fx.Option {
	return fx.Options(
		fx.Provide(
			mysql.NewRoleRepository, users.NewDirectory, accessCatalog.NewServices,
			members.NewMembersUsecase, source.NewRoleSource, membersHandler.NewMembersHandler,
		),
		accessInjections(),
		fx.Invoke(membersHandler.RegisterMembersRoutes),
	)
}

func accessInjections() fx.Option {
	return fx.Provide(
		func(r mysql.RoleRepository) members.GrantStore { return r },
		func(r mysql.RoleRepository) source.GrantReader { return r },
		func(s accessCatalog.Services) members.ServiceFinder { return s },
		func(u services.ServicesUsecase) accessCatalog.ServiceGetter { return u },
		func(u identityUsers.UsersUsecase) users.UserFinder { return u },
		func(d users.Directory) members.UserDirectory { return d },
		func(p authz.Policy) members.Authorizer { return p },
		func(b *eventbus.Bus) members.Publisher { return b },
		func(u members.MembersUsecase) membersHandler.Members { return u },
	)
}
