package postgres

import (
	"context"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type reviewRepository struct{ tx pgx.Tx }

const reviewColumns = `v.id,a.request_id,v.assignment_id,v.reviewer_id,v.reviewee_id,v.rating,v.feedback_text,v.input_hash,v.created_at,
	u.nickname,u.real_name,u.display_identity,u.status,ur.average,ur.count,
	h.nickname,h.real_name,h.display_identity,h.status,hr.average,hr.count`

const reviewJoins = `FROM reviews v JOIN request_assignments a ON a.id=v.assignment_id
	JOIN users u ON u.id=v.reviewer_id JOIN users h ON h.id=v.reviewee_id
	LEFT JOIN LATERAL(SELECT avg(rating)::float8 AS average,count(*) AS count FROM reviews WHERE reviewee_id=u.id)ur ON true
	LEFT JOIN LATERAL(SELECT avg(rating)::float8 AS average,count(*) AS count FROM reviews WHERE reviewee_id=h.id)hr ON true `

func scanReview(row pgx.Row) (domain.Review, bool, error) {
	var v domain.Review
	var reviewer, reviewee domain.AuthUser
	err := row.Scan(&v.ID, &v.RequestID, &v.AssignmentID, &v.ReviewerID, &v.RevieweeID,
		&v.Input.Rating, &v.Input.FeedbackText, &v.InputHash, &v.CreatedAt,
		&reviewer.Nickname, &reviewer.RealName, &reviewer.DisplayIdentity, &reviewer.Status, &v.Reviewer.RatingAverage, &v.Reviewer.RatingCount,
		&reviewee.Nickname, &reviewee.RealName, &reviewee.DisplayIdentity, &reviewee.Status, &v.Reviewee.RatingAverage, &v.Reviewee.RatingCount)
	if err == pgx.ErrNoRows {
		return domain.Review{}, false, nil
	}
	if err != nil {
		return domain.Review{}, false, err
	}
	v.Reviewer.ID, v.Reviewer.DisplayName = v.ReviewerID, reviewer.DisplayName()
	v.Reviewee.ID, v.Reviewee.DisplayName = v.RevieweeID, reviewee.DisplayName()
	v.Reviewer.Deleted, v.Reviewee.Deleted = reviewer.Status == "deleted", reviewee.Status == "deleted"
	return v, true, nil
}

func (r *reviewRepository) List(ctx context.Context, assignmentID int64) (domain.ReviewList, error) {
	rows, err := r.tx.Query(ctx, `SELECT `+reviewColumns+` `+reviewJoins+`WHERE v.assignment_id=$1 ORDER BY v.created_at DESC,v.id DESC`, assignmentID)
	if err != nil {
		return domain.ReviewList{}, err
	}
	defer rows.Close()
	result := domain.ReviewList{Items: make([]domain.Review, 0)}
	for rows.Next() {
		v, _, err := scanReview(rows)
		if err != nil {
			return domain.ReviewList{}, err
		}
		result.Items = append(result.Items, v)
	}
	result.Total = len(result.Items)
	return result, rows.Err()
}

func (r *reviewRepository) FindByKey(ctx context.Context, actor int64, key string) (domain.Review, bool, error) {
	return scanReview(r.tx.QueryRow(ctx, `SELECT `+reviewColumns+` `+reviewJoins+`WHERE v.reviewer_id=$1 AND v.client_key=$2`, actor, key))
}

func (r *reviewRepository) Exists(ctx context.Context, assignmentID, actor int64) (bool, error) {
	var found bool
	err := r.tx.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM reviews WHERE assignment_id=$1 AND reviewer_id=$2)`, assignmentID, actor).Scan(&found)
	return found, err
}

func (r *reviewRepository) Insert(ctx context.Context, v domain.Review, key string) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO reviews(assignment_id,reviewer_id,reviewee_id,rating,feedback_text,client_key,input_hash,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, v.AssignmentID, v.ReviewerID, v.RevieweeID, v.Input.Rating, v.Input.FeedbackText, key, v.InputHash, v.CreatedAt)
	return err
}
