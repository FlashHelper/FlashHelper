package usecase

import (
	"context"

	"FlashHelper/internal/domain"
)

// NotificationWriter returns false for a duplicate event or an ineligible recipient.
type NotificationWriter interface {
	Create(context.Context, domain.Notification) (bool, error)
}

// Repositories contains only adapters bound to the current transaction.
// Add repositories when a use case needs them, not before.
type Repositories struct {
	Notifications       NotificationWriter
	NotificationInbox   NotificationInbox
	Users               AuthUsers
	Profiles            ProfileUsers
	Catalog             CatalogRepository
	Requests            RequestRepository
	Wallets             RequestWallet
	NearbyNotifications NearbyNotificationWriter
	Lifecycle           LifecycleRepository
	Queries             QueryRepository
	Messages            MessageRepository
	Reviews             ReviewRepository
	Reports             ReportRepository
	Moderation          ModerationRepository
	Accounts            AccountRepository
	Maintenance         MaintenanceRepository
}

type Transactor interface {
	WithinTransaction(context.Context, func(Repositories) error) error
}
