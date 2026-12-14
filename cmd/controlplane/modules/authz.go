package modules

import (
	"github.com/adrianozp/kalzone/app/access/usecases/source"
	"github.com/adrianozp/kalzone/app/authz"
	"github.com/adrianozp/kalzone/app/catalog/usecases/environments"
	"go.uber.org/fx"
)

func Authz() fx.Option {
	return fx.Provide(
		authz.NewPolicy,
		func(s source.RoleSource) authz.RoleReader { return s },
		func(u environments.EnvironmentsUsecase) authz.ProtectionReader { return u },
	)
}
