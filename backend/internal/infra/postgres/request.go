package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type requestRepository struct{ tx pgx.Tx }

func (r *requestRepository) LockActor(ctx context.Context, id int64) (domain.AuthUser, error) {
	return scanUser(r.tx.QueryRow(ctx, userQuery+`WHERE u.id=$1 FOR NO KEY UPDATE OF u`, id))
}

const requestColumns = `r.id,r.requester_id,r.title,r.description,r.category,r.estimated_minutes,
	r.meeting_details,r.status,r.input_hash,r.client_key,r.created_at,r.expires_at,
	a.accepted_at,a.meeting_details,a.ended_at,r.helper_done_at,r.completed_at,r.closed_at,r.disputed_from_status,r.notified_helper_count,
	l.id,l.code,l.campus,l.name,l.latitude,l.longitude,l.active,
	u.nickname,u.real_name,u.display_identity,u.status,ur.average,ur.count,
	h.id,h.nickname,h.real_name,h.display_identity,h.status,hr.average,coalesce(hr.count,0)`

const requestJoins = `FROM requests r JOIN locations l ON l.id=r.location_id JOIN users u ON u.id=r.requester_id
	LEFT JOIN request_assignments a ON a.request_id=r.id AND a.withdrawn_at IS NULL
	LEFT JOIN users h ON h.id=a.helper_id
	LEFT JOIN LATERAL (SELECT avg(rating)::float8 AS average,count(*) AS count FROM reviews WHERE reviewee_id=u.id) ur ON true
	LEFT JOIN LATERAL (SELECT avg(rating)::float8 AS average,count(*) AS count FROM reviews WHERE reviewee_id=h.id) hr ON true `

const requestQuery = `SELECT ` + requestColumns + ` ` + requestJoins

func (r *requestRepository) FindByKey(ctx context.Context, userID int64, key string) (domain.HelpRequest, bool, error) {
	return scanRequest(r.tx.QueryRow(ctx, requestQuery+`WHERE r.requester_id=$1 AND r.client_key=$2`, userID, key))
}

func scanRequest(row pgx.Row) (domain.HelpRequest, bool, error) {
	var result domain.HelpRequest
	var nickname, realName *string
	var identity, userStatus string
	var helperID *int64
	var helperNickname, helperRealName, helperIdentity, helperStatus *string
	var helperAverage *float64
	var helperCount int
	err := row.Scan(
		&result.ID, &result.RequesterID, &result.Input.Title, &result.Input.Description, &result.Input.Category, &result.Input.EstimatedMinutes,
		&result.MeetingDetails, &result.Status, &result.InputHash, &result.ClientKey, &result.CreatedAt, &result.ExpiresAt,
		&result.AcceptedAt, &result.HelperMeetingDetails, &result.AssignmentEndedAt, &result.HelperDoneAt, &result.CompletedAt, &result.ClosedAt, &result.DisputedFromStatus, &result.NotifiedHelperCount,
		&result.Location.ID, &result.Location.Code, &result.Location.Campus, &result.Location.Name, &result.Location.Position.Latitude, &result.Location.Position.Longitude, &result.Location.Active,
		&nickname, &realName, &identity, &userStatus, &result.Requester.RatingAverage, &result.Requester.RatingCount,
		&helperID, &helperNickname, &helperRealName, &helperIdentity, &helperStatus, &helperAverage, &helperCount)
	if err == pgx.ErrNoRows {
		return domain.HelpRequest{}, false, nil
	}
	if err != nil {
		return domain.HelpRequest{}, false, err
	}
	result.Requester.ID = result.RequesterID
	result.Requester.DisplayName = (domain.AuthUser{Nickname: nickname, RealName: realName, DisplayIdentity: identity, Status: userStatus}).DisplayName()
	result.Requester.Deleted = userStatus == "deleted"
	result.Input.LocationID = result.Location.ID
	if helperID != nil && helperIdentity != nil {
		status := ""
		if helperStatus != nil {
			status = *helperStatus
		}
		result.Helper = &domain.PublicUser{ID: *helperID, DisplayName: (domain.AuthUser{Nickname: helperNickname, RealName: helperRealName, DisplayIdentity: *helperIdentity, Status: status}).DisplayName(), Deleted: status == "deleted", RatingAverage: helperAverage, RatingCount: helperCount}
	}
	return result, true, nil
}

func (r *requestRepository) LockExpiredUnclaimed(ctx context.Context, userID int64, now time.Time) ([]domain.RequestState, error) {
	rows, err := r.tx.Query(ctx, `SELECT `+stateColumns+` FROM requests r WHERE r.requester_id=$1 AND r.status='open' AND r.expires_at<=$2
		AND NOT EXISTS (SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.withdrawn_at IS NULL)
		AND NOT EXISTS (SELECT 1 FROM reports p WHERE p.request_id=r.id AND p.blocks_settlement AND p.status IN ('open','under_review'))
		ORDER BY r.id FOR UPDATE OF r`, userID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var states []domain.RequestState
	for rows.Next() {
		state, err := scanState(rows)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, rows.Err()
}

func (r *requestRepository) SaveState(ctx context.Context, state domain.RequestState, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE requests SET status=$2,point_state=$3,helper_done_at=$4,completed_at=$5,
		closed_at=$6,disputed_from_status=$7,updated_at=$8,moderation_hold=$9 WHERE id=$1`, state.ID, state.Status, state.PointState, state.HelperDoneAt, state.CompletedAt, state.ClosedAt, state.DisputedFromStatus, now, state.ModerationHold)
	return err
}

func (r *requestRepository) CountActive(ctx context.Context, userID int64) (int, error) {
	var count int
	err := r.tx.QueryRow(ctx, `SELECT count(*) FROM requests WHERE requester_id=$1 AND status IN ('open','in_progress','awaiting_confirmation','disputed')`, userID).Scan(&count)
	return count, err
}

func (r *requestRepository) Insert(ctx context.Context, userID int64, key, hash string, input domain.CreateRequestInput, now time.Time) (int64, error) {
	var id int64
	err := r.tx.QueryRow(ctx, `INSERT INTO requests (requester_id,location_id,title,description,category,estimated_minutes,meeting_details,
		client_key,input_hash,created_at,updated_at,expires_at) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$10,$11) RETURNING id`,
		userID, input.LocationID, input.Title, input.Description, input.Category, input.EstimatedMinutes, input.MeetingDetails, key, hash, now, now.Add(domain.RequestLifetime)).Scan(&id)
	return id, err
}

func (r *requestRepository) SetNotifiedCount(ctx context.Context, id int64, count int) error {
	_, err := r.tx.Exec(ctx, `UPDATE requests SET notified_helper_count=$2 WHERE id=$1`, id, count)
	return err
}

type requestWallet struct{ tx pgx.Tx }

func (r *requestWallet) Balance(ctx context.Context, id int64) (int, error) {
	var balance int
	err := r.tx.QueryRow(ctx, `SELECT point_balance FROM users WHERE id=$1`, id).Scan(&balance)
	return balance, err
}

func (r *requestWallet) Adjust(ctx context.Context, id int64, amount int, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE users SET point_balance=point_balance+$2,updated_at=$3 WHERE id=$1`, id, amount, now)
	return err
}

func (r *requestWallet) Record(ctx context.Context, p domain.PointEntry) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO point_transactions (user_id,request_id,type,amount,created_at) VALUES ($1,$2,$3,$4,$5)`, p.UserID, p.RequestID, p.Type, p.Amount, p.CreatedAt)
	return err
}
