package postgres

import (
	"context"
	"time"

	"github.com/jackc/pgx/v5"
)

type accountRepository struct{ tx pgx.Tx }

func (r *accountRepository) HasActiveRequests(ctx context.Context, actor int64) (bool, error) {
	var active bool
	err := r.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM requests r WHERE r.status IN('open','in_progress','awaiting_confirmation','disputed')
		AND (r.requester_id=$1 OR EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.helper_id=$1 AND a.withdrawn_at IS NULL)))`, actor).Scan(&active)
	return active, err
}

func (r *accountRepository) Delete(ctx context.Context, actor int64, now time.Time) error {
	if _, err := r.tx.Exec(ctx, `DELETE FROM notifications WHERE user_id=$1`, actor); err != nil {
		return err
	}
	if _, err := r.tx.Exec(ctx, `DELETE FROM reviews WHERE reviewer_id=$1`, actor); err != nil {
		return err
	}
	_, err := r.tx.Exec(ctx, `UPDATE users SET status='deleted',deleted_at=$2,updated_at=$2,token_version=token_version+1,
		email=NULL,nickname=NULL,real_name=NULL,home_campus=NULL,display_identity='nickname',role='user',
		available_location_id=NULL,location_updated_at=NULL,available_to_help=false,share_approximate_location=false,notifications_enabled=false
		WHERE id=$1`, actor, now)
	return err
}
