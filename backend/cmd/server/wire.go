//go:build wireinject

//go:generate go tool wire

package main

import (
	"context"

	"FlashHelper/internal/config"
	httpdelivery "FlashHelper/internal/delivery/http"
	authinfra "FlashHelper/internal/infra/auth"
	"FlashHelper/internal/infra/postgres"
	"FlashHelper/internal/usecase"

	"github.com/google/wire"
)

func InitializeServer(ctx context.Context, cfg *config.Config) (*Application, func(), error) {
	wire.Build(
		postgres.NewDB,
		postgres.NewTransactions,
		wire.Bind(new(usecase.Transactor), new(*postgres.Transactions)),
		provideClock,
		usecase.NewNotifications,
		postgres.NewUsers,
		wire.Bind(new(usecase.UserReader), new(*postgres.Users)),
		authinfra.NewGoogle,
		wire.Bind(new(usecase.GoogleVerifier), new(*authinfra.Google)),
		authinfra.NewTokens,
		wire.Bind(new(usecase.AccessTokens), new(*authinfra.Tokens)),
		usecase.NewAuth,
		wire.Bind(new(httpdelivery.Authentication), new(*usecase.Auth)),
		httpdelivery.NewAuthHandler,
		httpdelivery.NewRouter,
		wire.Struct(new(Application), "*"),
	)
	return nil, nil, nil
}
