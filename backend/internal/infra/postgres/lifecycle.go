package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type RequestLookup struct{ pool *pgxpool.Pool }

func NewRequestLookup(pool *pgxpool.Pool) *RequestLookup { return &RequestLookup{pool: pool} }

func (r *RequestLookup) Participants(ctx context.Context, id int64) (domain.Participants, error) {
	var p domain.Participants
	err := r.pool.QueryRow(ctx, `SELECT r.requester_id,coalesce(a.id,0),coalesce(a.helper_id,0) FROM requests r
		LEFT JOIN request_assignments a ON a.request_id=r.id AND a.withdrawn_at IS NULL WHERE r.id=$1`, id).Scan(&p.RequesterID, &p.AssignmentID, &p.HelperID)
	if err == pgx.ErrNoRows {
		return p, domain.RequestNotFound()
	}
	return p, err
}

func (r *RequestLookup) DueRequesterIDs(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := r.pool.Query(ctx, `SELECT r.requester_id FROM requests r WHERE r.status='open' AND r.expires_at<=$1
		AND NOT EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.withdrawn_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM reports p WHERE p.request_id=r.id AND p.blocks_settlement AND p.status IN ('open','under_review'))
		GROUP BY r.requester_id ORDER BY min(r.expires_at),r.requester_id LIMIT $2`, now, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

type lifecycleRepository struct{ tx pgx.Tx }

func (r *lifecycleRepository) LockUsers(ctx context.Context, ids []int64) ([]domain.AuthUser, error) {
	rows, err := r.tx.Query(ctx, userQuery+`WHERE u.id=ANY($1) ORDER BY u.id FOR NO KEY UPDATE OF u`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var users []domain.AuthUser
	for rows.Next() {
		user, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		users = append(users, user)
	}
	return users, rows.Err()
}

const stateColumns = `r.id,r.requester_id,r.status,r.point_state,r.expires_at,r.helper_done_at,r.completed_at,r.closed_at,r.disputed_from_status,r.moderation_hold`

func scanState(row pgx.Row) (domain.RequestState, error) {
	var s domain.RequestState
	err := row.Scan(&s.ID, &s.RequesterID, &s.Status, &s.PointState, &s.ExpiresAt, &s.HelperDoneAt, &s.CompletedAt, &s.ClosedAt, &s.DisputedFromStatus, &s.ModerationHold)
	return s, err
}

func (r *lifecycleRepository) LockRequest(ctx context.Context, id int64) (domain.RequestState, error) {
	s, err := scanState(r.tx.QueryRow(ctx, `SELECT `+stateColumns+` FROM requests r WHERE r.id=$1 FOR UPDATE OF r`, id))
	if err == pgx.ErrNoRows {
		return s, domain.RequestNotFound()
	}
	return s, err
}

func (r *lifecycleRepository) LockAssignment(ctx context.Context, id int64) (*domain.Assignment, error) {
	var a domain.Assignment
	err := r.tx.QueryRow(ctx, `SELECT id,request_id,helper_id,accepted_at,withdrawn_at,ended_at FROM request_assignments
		WHERE request_id=$1 AND withdrawn_at IS NULL FOR UPDATE`, id).Scan(&a.ID, &a.RequestID, &a.HelperID, &a.AcceptedAt, &a.WithdrawnAt, &a.EndedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	return &a, err
}

func (r *lifecycleRepository) HasBlockingReports(ctx context.Context, id int64) (bool, error) {
	var blocked bool
	err := r.tx.QueryRow(ctx, `SELECT moderation_hold OR EXISTS(SELECT 1 FROM reports WHERE request_id=$1 AND blocks_settlement AND status IN('open','under_review')) FROM requests WHERE id=$1`, id).Scan(&blocked)
	return blocked, err
}

func (r *lifecycleRepository) CreateAssignment(ctx context.Context, requestID, helperID int64, now time.Time) (domain.Assignment, error) {
	a := domain.Assignment{RequestID: requestID, HelperID: helperID, AcceptedAt: now}
	err := r.tx.QueryRow(ctx, `INSERT INTO request_assignments(request_id,helper_id,accepted_at,meeting_details)
		SELECT id,$2,$3,meeting_details FROM requests WHERE id=$1 RETURNING id`, requestID, helperID, now).Scan(&a.ID)
	return a, err
}

func (r *lifecycleRepository) EndAssignment(ctx context.Context, id int64, withdrawn bool, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE request_assignments SET ended_at=$2,withdrawn_at=CASE WHEN $3 THEN $2::timestamptz ELSE NULL END WHERE id=$1`, id, now, withdrawn)
	return err
}

func (r *lifecycleRepository) View(ctx context.Context, id int64) (domain.HelpRequest, error) {
	view, found, err := scanRequest(r.tx.QueryRow(ctx, requestQuery+`WHERE r.id=$1`, id))
	if err != nil {
		return view, err
	}
	if !found {
		return view, domain.RequestNotFound()
	}
	return view, nil
}
