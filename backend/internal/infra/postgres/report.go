package postgres

import (
	"context"
	"encoding/json"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type reportRepository struct{ tx pgx.Tx }

const reportColumns = `r.id,r.request_id,r.assignment_id,r.reporter_id,r.reason_code,r.reason,r.input_hash,r.status,r.blocks_settlement,r.created_at,r.resolved_at,r.resolution`

func scanReport(row pgx.Row) (domain.Report, bool, error) {
	var r domain.Report
	err := row.Scan(&r.ID, &r.RequestID, &r.AssignmentID, &r.ReporterID, &r.Input.ReasonCode, &r.Input.Reason, &r.InputHash,
		&r.Status, &r.BlocksSettlement, &r.CreatedAt, &r.ResolvedAt, &r.Resolution)
	if err == pgx.ErrNoRows {
		return domain.Report{}, false, nil
	}
	return r, err == nil, err
}

func (r *reportRepository) LatestAssignment(ctx context.Context, requestID, helperID int64) (*domain.Assignment, error) {
	var a domain.Assignment
	err := r.tx.QueryRow(ctx, `SELECT id,request_id,helper_id,accepted_at,withdrawn_at,ended_at FROM request_assignments
		WHERE request_id=$1 AND ($2::bigint=0 OR helper_id=$2) ORDER BY accepted_at DESC,id DESC LIMIT 1`, requestID, helperID).
		Scan(&a.ID, &a.RequestID, &a.HelperID, &a.AcceptedAt, &a.WithdrawnAt, &a.EndedAt)
	if err == pgx.ErrNoRows {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &a, nil
}

func (r *reportRepository) Evidence(ctx context.Context, ids []int64) ([]domain.EvidenceMessage, error) {
	rows, err := r.tx.Query(ctx, `SELECT m.id,a.request_id,m.assignment_id,m.sender_id,m.text,m.created_at,a.ended_at FROM chat_messages m
		JOIN request_assignments a ON a.id=m.assignment_id WHERE m.id=ANY($1) ORDER BY m.id FOR SHARE OF m`, ids)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.EvidenceMessage, 0, len(ids))
	for rows.Next() {
		var m domain.EvidenceMessage
		if err := rows.Scan(&m.ID, &m.RequestID, &m.AssignmentID, &m.SenderID, &m.Text, &m.CreatedAt, &m.EndedAt); err != nil {
			return nil, err
		}
		m.CreatedAt = m.CreatedAt.UTC()
		result = append(result, m)
	}
	return result, rows.Err()
}

func (r *reportRepository) FindByKey(ctx context.Context, actor int64, key string) (domain.Report, bool, error) {
	return scanReport(r.tx.QueryRow(ctx, `SELECT `+reportColumns+` FROM reports r WHERE reporter_id=$1 AND client_key=$2`, actor, key))
}

func (r *reportRepository) Insert(ctx context.Context, v domain.Report, key string, evidence []domain.EvidenceMessage) error {
	var snapshot []byte
	if len(evidence) != 0 {
		var err error
		snapshot, err = json.Marshal(evidence)
		if err != nil {
			return err
		}
	}
	_, err := r.tx.Exec(ctx, `INSERT INTO reports(request_id,assignment_id,reporter_id,reason_code,reason,status,blocks_settlement,client_key,input_hash,created_at,evidence_snapshot)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11)`, v.RequestID, v.AssignmentID, v.ReporterID, v.Input.ReasonCode, v.Input.Reason,
		v.Status, v.BlocksSettlement, key, v.InputHash, v.CreatedAt, snapshot)
	return err
}

func (r *reportRepository) List(ctx context.Context, requestID, actor int64, page domain.Page) (domain.ReportList, error) {
	rows, err := r.tx.Query(ctx, `WITH filtered AS MATERIALIZED(SELECT `+reportColumns+` FROM reports r WHERE r.request_id=$1 AND r.reporter_id=$2),
		paged AS(SELECT * FROM filtered ORDER BY created_at DESC,id DESC LIMIT $3 OFFSET $4),total AS(SELECT count(*) AS count FROM filtered)
		SELECT total.count,paged.* FROM total LEFT JOIN paged ON true ORDER BY paged.created_at DESC,paged.id DESC`, requestID, actor, page.Limit, page.Offset)
	if err != nil {
		return domain.ReportList{}, err
	}
	defer rows.Close()
	result := domain.ReportList{Items: make([]domain.Report, 0)}
	for rows.Next() {
		total, empty, err := emptyPage(rows)
		if err != nil {
			return domain.ReportList{}, err
		}
		if empty {
			result.Total = total
			continue
		}
		v, _, err := scanReport(pageRow{row: rows, total: &result.Total})
		if err != nil {
			return domain.ReportList{}, err
		}
		result.Items = append(result.Items, v)
	}
	return result, rows.Err()
}

func (r *reportRepository) Lock(ctx context.Context, id int64) (domain.Report, error) {
	v, found, err := scanReport(r.tx.QueryRow(ctx, `SELECT `+reportColumns+` FROM reports r WHERE r.id=$1 FOR UPDATE`, id))
	if err != nil {
		return domain.Report{}, err
	}
	if !found {
		return domain.Report{}, &domain.Error{Kind: domain.NotFound, Code: "NOT_FOUND", Message: "Report not found."}
	}
	return v, nil
}

func (r *reportRepository) Resolve(ctx context.Context, id int64, status, resolution string, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE reports SET status=$2,resolution=$3,resolved_at=$4 WHERE id=$1`, id, status, resolution, now)
	return err
}

func (r *reportRepository) ReadEvidence(ctx context.Context, id int64) ([]domain.EvidenceMessage, error) {
	var encoded []byte
	if err := r.tx.QueryRow(ctx, `SELECT evidence_snapshot FROM reports WHERE id=$1`, id).Scan(&encoded); err != nil {
		return nil, err
	}
	result := make([]domain.EvidenceMessage, 0)
	if len(encoded) != 0 {
		if err := json.Unmarshal(encoded, &result); err != nil {
			return nil, err
		}
	}
	return result, nil
}
