package postgres

import (
	"context"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type notificationRepository struct{ tx pgx.Tx }

func (r *notificationRepository) Create(ctx context.Context, n domain.Notification) (bool, error) {
	result, err := r.tx.Exec(ctx, `
		INSERT INTO notifications (user_id, request_id, type, title, body, event_key, created_at)
		SELECT id, $2, $3, $4, $5, $6, $7 FROM users
		WHERE id = $1 AND status = 'active' AND notifications_enabled
		ON CONFLICT (user_id, event_key) DO NOTHING`,
		n.UserID, n.RequestID, n.Type, n.Title, n.Body, n.EventKey, n.CreatedAt)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}
