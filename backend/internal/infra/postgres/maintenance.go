package postgres

import (
	"context"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"

	"github.com/jackc/pgx/v5"
)

type maintenanceRepository struct{ tx pgx.Tx }

func (r *maintenanceRepository) UserCandidates(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := r.tx.Query(ctx, `SELECT id FROM users WHERE location_updated_at<=$1 OR
		(status='deleted' AND google_subject_hash IS NOT NULL AND deleted_at<=$2) ORDER BY id LIMIT $3`, now.Add(-domain.HelperLocationLifetime), now.Add(-domain.SubjectRetention), limit)
	if err != nil {
		return nil, err
	}
	return readOwnerIDs(rows)
}

func (r *maintenanceRepository) RequestCandidates(ctx context.Context, now time.Time, limit int) ([]int64, error) {
	rows, err := r.tx.Query(ctx, `SELECT r.id FROM requests r WHERE
		(r.closed_at<=$1 AND r.chat_purged_at IS NULL) OR
		EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.ended_at<=$1 AND a.private_purged_at IS NULL) OR
		EXISTS(SELECT 1 FROM reports p WHERE p.request_id=r.id AND p.status IN('resolved','dismissed') AND p.resolved_at<=$2 AND p.evidence_snapshot IS NOT NULL)
		ORDER BY r.id LIMIT $3`, now.Add(-domain.PrivateRequestLifetime), now.Add(-domain.EvidenceRetention), limit)
	if err != nil {
		return nil, err
	}
	return readOwnerIDs(rows)
}

func (r *maintenanceRepository) PurgeUser(ctx context.Context, id int64, now time.Time) (usecase.MaintenanceStats, error) {
	var stats usecase.MaintenanceStats
	result, err := r.tx.Exec(ctx, `UPDATE users SET available_location_id=NULL,location_updated_at=NULL,available_to_help=false,updated_at=$3
		WHERE id=$1 AND location_updated_at<=$2`, id, now.Add(-domain.HelperLocationLifetime), now)
	if err != nil {
		return stats, err
	}
	stats.Locations = int(result.RowsAffected())
	result, err = r.tx.Exec(ctx, `UPDATE users SET google_subject_hash=NULL,updated_at=$3 WHERE id=$1 AND status='deleted' AND google_subject_hash IS NOT NULL AND deleted_at<=$2`, id, now.Add(-domain.SubjectRetention), now)
	if err != nil {
		return stats, err
	}
	stats.SubjectHMACs = int(result.RowsAffected())
	return stats, nil
}

func (r *maintenanceRepository) PurgeRequest(ctx context.Context, id int64, now time.Time) (usecase.MaintenanceStats, error) {
	var stats usecase.MaintenanceStats
	result, err := r.tx.Exec(ctx, `DELETE FROM chat_messages m USING request_assignments a WHERE m.assignment_id=a.id AND a.request_id=$1 AND a.ended_at<=$2`, id, now.Add(-domain.PrivateRequestLifetime))
	if err != nil {
		return stats, err
	}
	stats.Messages = int(result.RowsAffected())
	result, err = r.tx.Exec(ctx, `UPDATE request_assignments SET meeting_details=NULL,private_purged_at=$3 WHERE request_id=$1 AND ended_at<=$2 AND private_purged_at IS NULL`, id, now.Add(-domain.PrivateRequestLifetime), now)
	if err != nil {
		return stats, err
	}
	stats.Assignments = int(result.RowsAffected())
	result, err = r.tx.Exec(ctx, `UPDATE requests SET meeting_details=NULL,chat_purged_at=$3 WHERE id=$1 AND closed_at<=$2 AND chat_purged_at IS NULL`, id, now.Add(-domain.PrivateRequestLifetime), now)
	if err != nil {
		return stats, err
	}
	stats.RequestDetails = int(result.RowsAffected())
	result, err = r.tx.Exec(ctx, `UPDATE reports SET evidence_snapshot=NULL WHERE request_id=$1 AND status IN('resolved','dismissed') AND resolved_at<=$2 AND evidence_snapshot IS NOT NULL`, id, now.Add(-domain.EvidenceRetention))
	if err != nil {
		return stats, err
	}
	stats.Evidence = int(result.RowsAffected())
	return stats, nil
}
