package modules

import (
	"github.com/klzn-labs/kalzone/app/access/usecases/source"
	"github.com/klzn-labs/kalzone/app/authz"
	"github.com/klzn-labs/kalzone/app/catalog/usecases/environments"
	"go.uber.org/fx"
)

func Authz() fx.Option {
	return fx.Provide(
		authz.NewPolicy,
		func(s source.RoleSource) authz.RoleReader { return s },
		func(u environments.EnvironmentsUsecase) authz.ProtectionReader { return u },
	)
}
