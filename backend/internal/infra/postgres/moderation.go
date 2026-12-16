package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type moderationRepository struct{ tx pgx.Tx }

func (r *moderationRepository) PendingReports(ctx context.Context, actor int64, limit int) ([]domain.PendingReport, error) {
	rows, err := r.tx.Query(ctx, `SELECT p.id,p.request_id,p.status,p.blocks_settlement,p.created_at FROM reports p JOIN requests r ON r.id=p.request_id
		WHERE p.status IN('open','under_review') AND r.requester_id<>$1 AND p.reporter_id<>$1
		AND NOT EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.helper_id=$1)
		ORDER BY p.blocks_settlement DESC,p.created_at,p.id LIMIT $2`, actor, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.PendingReport, 0)
	for rows.Next() {
		var p domain.PendingReport
		if err := rows.Scan(&p.ID, &p.RequestID, &p.Status, &p.BlocksSettlement, &p.CreatedAt); err != nil {
			return nil, err
		}
		result = append(result, p)
	}
	return result, rows.Err()
}

func (r *moderationRepository) Audit(ctx context.Context, a domain.ModerationAudit) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO moderation_actions(actor_id,target_user_id,actor_kind,request_id,report_id,action,reason_code,note,created_at)
		VALUES($1,NULLIF($2::bigint,0),'moderator',NULLIF($3::bigint,0),NULLIF($4::bigint,0),$5,$5,$6,$7)`,
		a.ActorID, a.TargetUserID, a.RequestID, a.ReportID, a.Action, a.Reason, a.CreatedAt)
	return err
}

func (r *moderationRepository) SetSuspension(ctx context.Context, id int64, suspended bool, now time.Time) error {
	status := "active"
	if suspended {
		status = "suspended"
	}
	_, err := r.tx.Exec(ctx, `UPDATE users SET status=$2,token_version=token_version+1,updated_at=$3 WHERE id=$1`, id, status, now)
	return err
}
