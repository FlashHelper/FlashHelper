package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type messageRepository struct{ tx pgx.Tx }

const messageColumns = `m.id,m.assignment_id,a.request_id,m.sender_id,m.text,m.input_hash,m.created_at,
	u.nickname,u.real_name,u.display_identity,u.status,ratings.average,ratings.count`
const messageJoins = `FROM chat_messages m JOIN request_assignments a ON a.id=m.assignment_id JOIN users u ON u.id=m.sender_id
	LEFT JOIN LATERAL(SELECT avg(rating)::float8 AS average,count(*)AS count FROM reviews WHERE reviewee_id=u.id)ratings ON true `

func scanMessage(row pgx.Row) (domain.Message, bool, error) {
	var m domain.Message
	var user domain.AuthUser
	err := row.Scan(&m.ID, &m.AssignmentID, &m.RequestID, &m.SenderID, &m.Text, &m.InputHash, &m.CreatedAt,
		&user.Nickname, &user.RealName, &user.DisplayIdentity, &user.Status, &m.Sender.RatingAverage, &m.Sender.RatingCount)
	if err == pgx.ErrNoRows {
		return m, false, nil
	}
	if err != nil {
		return domain.Message{}, false, err
	}
	m.Sender.ID = m.SenderID
	m.Sender.DisplayName = user.DisplayName()
	m.Sender.Deleted = user.Status == "deleted"
	return m, true, nil
}
func (r *messageRepository) FindByKey(ctx context.Context, actor int64, key string) (domain.Message, bool, error) {
	return scanMessage(r.tx.QueryRow(ctx, `SELECT `+messageColumns+` `+messageJoins+`WHERE m.sender_id=$1 AND m.client_key=$2`, actor, key))
}
func (r *messageRepository) Insert(ctx context.Context, assignmentID, actor int64, key, hash, text string, now time.Time) (int64, error) {
	var id int64
	err := r.tx.QueryRow(ctx, `INSERT INTO chat_messages(assignment_id,sender_id,text,client_key,input_hash,created_at)VALUES($1,$2,$3,$4,$5,$6)RETURNING id`, assignmentID, actor, text, key, hash, now).Scan(&id)
	return id, err
}
func (r *messageRepository) List(ctx context.Context, scope domain.MessageScope, page domain.Page) (domain.MessageList, error) {
	rows, err := r.tx.Query(ctx, `WITH filtered AS MATERIALIZED(
		SELECT m.id,m.created_at FROM chat_messages m JOIN request_assignments a ON a.id=m.assignment_id
		WHERE a.request_id=$1 AND ($2::bigint IS NULL OR m.assignment_id=$2) AND (a.ended_at IS NULL OR a.ended_at + interval '24 hours' > $5)),
		paged AS(SELECT id FROM filtered ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4),
		page_data(message_id,assignment_id,request_id,sender_id,text,input_hash,created_at,nickname,real_name,display_identity,sender_status,rating_average,rating_count)
		AS(SELECT `+messageColumns+` `+messageJoins+`JOIN paged ON paged.id=m.id),
		total AS(SELECT count(*)AS count FROM filtered)
		SELECT total.count,page_data.* FROM total LEFT JOIN page_data ON true ORDER BY page_data.created_at DESC,page_data.message_id DESC`, scope.RequestID, scope.AssignmentID, page.Limit, page.Offset, scope.Now)
	if err != nil {
		return domain.MessageList{}, err
	}
	defer rows.Close()
	result := domain.MessageList{Items: make([]domain.Message, 0)}
	for rows.Next() {
		total, empty, err := emptyPage(rows)
		if err != nil {
			return result, err
		}
		if empty {
			result.Total = total
			continue
		}
		m, _, err := scanMessage(pageRow{row: rows, total: &result.Total})
		if err != nil {
			return result, err
		}
		result.Items = append(result.Items, m)
	}
	return result, rows.Err()
}
