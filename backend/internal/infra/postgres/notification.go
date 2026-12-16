package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type notificationRepository struct{ tx pgx.Tx }

func (r *notificationRepository) Create(ctx context.Context, n domain.Notification) (bool, error) {
	result, err := r.tx.Exec(ctx, `
		INSERT INTO notifications (user_id, request_id, type, title, body, event_key, created_at)
		SELECT id, $2, $3, $4, $5, $6, $7 FROM users
		WHERE id = $1 AND status = 'active' AND notifications_enabled
		FOR KEY SHARE
		ON CONFLICT (user_id, event_key) DO NOTHING`,
		n.UserID, n.RequestID, n.Type, n.Title, n.Body, n.EventKey, n.CreatedAt)
	if err != nil {
		return false, err
	}
	return result.RowsAffected() == 1, nil
}

func (r *notificationRepository) List(ctx context.Context, userID int64, page domain.Page) (domain.NotificationList, error) {
	// One statement keeps totals and page contents on the same snapshot, including an empty page.
	rows, err := r.tx.Query(ctx, `WITH filtered AS MATERIALIZED (
		SELECT id,type,title,body,request_id,read_at,created_at FROM notifications WHERE user_id=$1
	), totals AS (
		SELECT count(*) AS total,count(*) FILTER (WHERE read_at IS NULL) AS unread_count FROM filtered
	), paged AS (
		SELECT * FROM filtered ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3
	)
	SELECT totals.total,totals.unread_count,paged.* FROM totals LEFT JOIN paged ON true
	ORDER BY paged.created_at DESC,paged.id DESC`, userID, page.Limit, page.Offset)
	if err != nil {
		return domain.NotificationList{}, err
	}
	defer rows.Close()
	result := domain.NotificationList{Items: make([]domain.Notification, 0)}
	for rows.Next() {
		var id *int64
		var kind, title, body *string
		var createdAt *time.Time
		var n domain.Notification
		if err := rows.Scan(&result.Total, &result.UnreadCount, &id, &kind, &title, &body, &n.RequestID, &n.ReadAt, &createdAt); err != nil {
			return domain.NotificationList{}, err
		}
		if id != nil {
			n.ID, n.UserID, n.Type, n.Title, n.Body, n.CreatedAt = *id, userID, *kind, *title, *body, *createdAt
			result.Items = append(result.Items, n)
		}
	}
	return result, rows.Err()
}

func (r *notificationRepository) LockOwners(ctx context.Context, ids []int64) (map[int64]int64, error) {
	rows, err := r.tx.Query(ctx, `SELECT id,user_id FROM notifications WHERE id=ANY($1) ORDER BY id FOR UPDATE`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := make(map[int64]int64, len(ids))
	for rows.Next() {
		var id, owner int64
		if err := rows.Scan(&id, &owner); err != nil {
			return nil, err
		}
		owners[id] = owner
	}
	return owners, rows.Err()
}

func (r *notificationRepository) MarkRead(ctx context.Context, userID int64, ids []int64, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE notifications SET read_at=$3 WHERE user_id=$1 AND id=ANY($2) AND read_at IS NULL`, userID, ids, now)
	return err
}
