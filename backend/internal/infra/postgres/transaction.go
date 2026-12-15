package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5/pgxpool"
)

const rollbackTimeout = 5 * time.Second

type Transactions struct{ pool *pgxpool.Pool }

func NewTransactions(pool *pgxpool.Pool) *Transactions { return &Transactions{pool: pool} }

func (s *Transactions) WithinTransaction(ctx context.Context, fn func(usecase.Repositories) error) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	// A canceled request must still release the connection and transaction.
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), rollbackTimeout)
		defer cancel()
		_ = tx.Rollback(cleanup)
	}()
	if err := fn(usecase.Repositories{Maintenance: &maintenanceRepository{tx: tx}, Accounts: &accountRepository{tx: tx}, Notifications: &notificationRepository{tx: tx}, NotificationInbox: &notificationRepository{tx: tx}, Users: &authUserRepository{tx: tx},
		Profiles: &profileRepository{authUserRepository{tx: tx}}, Catalog: &catalogRepository{tx: tx},
		Requests: &requestRepository{tx: tx}, Wallets: &requestWallet{tx: tx}, NearbyNotifications: &nearbyNotificationRepository{tx: tx}, Lifecycle: &lifecycleRepository{tx: tx}, Queries: &queryRepository{tx: tx}, Messages: &messageRepository{tx: tx}, Reviews: &reviewRepository{tx: tx}, Reports: &reportRepository{tx: tx}, Moderation: &moderationRepository{tx: tx}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

var _ usecase.Transactor = (*Transactions)(nil)
