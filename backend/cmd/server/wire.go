//go:build wireinject

//go:generate go tool wire

package main

import (
	"context"

	"FlashHelper/internal/config"
	httpdelivery "FlashHelper/internal/delivery/http"
	"FlashHelper/internal/infra"
	"FlashHelper/internal/infra/academic"
	authinfra "FlashHelper/internal/infra/auth"
	"FlashHelper/internal/infra/postgres"
	"FlashHelper/internal/usecase"

	"github.com/google/wire"
	"github.com/jackc/pgx/v5/pgxpool"
)

func InitializeServer(ctx context.Context, cfg *config.Config) (*Application, func(), error) {
	wire.Build(
		postgres.NewDB,
		postgres.NewTransactions,
		wire.Bind(new(usecase.Transactor), new(*postgres.Transactions)),
		provideClock,
		usecase.NewNotifications,
		wire.Bind(new(httpdelivery.NotificationService), new(*usecase.Notifications)),
		httpdelivery.NewNotificationHandler,
		postgres.NewUsers,
		wire.Bind(new(usecase.UserReader), new(*postgres.Users)),
		authinfra.NewGoogle,
		wire.Bind(new(usecase.GoogleVerifier), new(*authinfra.Google)),
		authinfra.NewTokens,
		wire.Bind(new(usecase.AccessTokens), new(*authinfra.Tokens)),
		usecase.NewAuth,
		wire.Bind(new(httpdelivery.Authentication), new(*usecase.Auth)),
		httpdelivery.NewAuthHandler,
		postgres.NewLocations,
		wire.Bind(new(usecase.LocationReader), new(*postgres.Locations)),
		usecase.NewProfiles,
		wire.Bind(new(httpdelivery.ProfileService), new(*usecase.Profiles)),
		httpdelivery.NewProfileHandler,
		academic.NewPolicy,
		usecase.NewRequests,
		wire.Bind(new(httpdelivery.RequestService), new(*usecase.Requests)),
		httpdelivery.NewRequestHandler,
		postgres.NewRequestLookup,
		wire.Bind(new(usecase.LifecycleReader), new(*postgres.RequestLookup)),
		usecase.NewLifecycle,
		wire.Bind(new(httpdelivery.LifecycleService), new(*usecase.Lifecycle)),
		httpdelivery.NewLifecycleHandler,
		postgres.NewQueryLookup,
		wire.Bind(new(usecase.QueryReader), new(*postgres.QueryLookup)),
		usecase.NewQueries,
		wire.Bind(new(httpdelivery.QueryService), new(*usecase.Queries)),
		httpdelivery.NewQueryHandler,
		usecase.NewChat,
		wire.Bind(new(httpdelivery.ChatService), new(*usecase.Chat)),
		httpdelivery.NewChatHandler,
		usecase.NewReviews,
		wire.Bind(new(httpdelivery.ReviewService), new(*usecase.Reviews)),
		httpdelivery.NewReviewHandler,
		usecase.NewReports,
		wire.Bind(new(httpdelivery.ReportService), new(*usecase.Reports)),
		httpdelivery.NewReportHandler,
		usecase.NewAccounts,
		wire.Bind(new(httpdelivery.AccountService), new(*usecase.Accounts)),
		httpdelivery.NewAccountHandler,
		wire.Bind(new(httpdelivery.HealthChecker), new(*pgxpool.Pool)),
		infra.NewSentryReporter,
		wire.Bind(new(httpdelivery.ErrorReporter), new(*infra.SentryReporter)),
		httpdelivery.NewRouter,
		wire.Struct(new(Application), "*"),
	)
	return nil, nil, nil
}
