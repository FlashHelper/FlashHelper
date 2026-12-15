package postgres

import (
	"context"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
)

type nearbyNotificationRepository struct{ tx pgx.Tx }

func (r *nearbyNotificationRepository) CreateNearby(ctx context.Context, target domain.NearbyNotification) (int, error) {
	n := target.Notification
	// Eligibility and insertion share a single statement snapshot. A generic
	// notification body never copies request text or private meeting details.
	result, err := r.tx.Exec(ctx, `INSERT INTO notifications (user_id,request_id,type,title,body,event_key,created_at)
		SELECT u.id,$1,$2,$3,$4,$5,$6 FROM users u JOIN locations l ON l.id=u.available_location_id
		WHERE u.id<>$7 AND u.status='active' AND u.available_to_help AND u.share_approximate_location
		AND u.notifications_enabled AND l.active AND l.campus=$8
		AND u.location_updated_at>$9 AND u.location_updated_at<=$6
		AND `+centroidDistanceSQL("$10::float8", "$11::float8")+`<=$12 FOR KEY SHARE OF u ON CONFLICT (user_id,event_key) DO NOTHING`,
		n.RequestID, n.Type, n.Title, n.Body, n.EventKey, n.CreatedAt, target.RequesterID, target.Location.Campus,
		target.FreshAfter, target.Location.Position.Latitude, target.Location.Position.Longitude, target.RadiusMeters)
	if err != nil {
		return 0, err
	}
	return int(result.RowsAffected()), nil
}
