package postgres

import (
	"context"
	"errors"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Users struct{ pool *pgxpool.Pool }

func NewUsers(pool *pgxpool.Pool) *Users { return &Users{pool: pool} }

const userQuery = `SELECT u.id, coalesce(u.email,''), u.nickname, u.real_name, u.home_campus,
	u.display_identity, u.status, u.role, u.token_version, u.share_approximate_location,
	u.notifications_enabled, u.available_to_help, u.available_location_id, u.location_updated_at,
	l.latitude, l.longitude,u.google_subject_hash,u.deleted_at FROM users u LEFT JOIN locations l ON l.id = u.available_location_id `

func scanUser(row pgx.Row) (domain.AuthUser, error) {
	var user domain.AuthUser
	var lat, lon *float64
	err := row.Scan(&user.ID, &user.Email, &user.Nickname, &user.RealName, &user.HomeCampus,
		&user.DisplayIdentity, &user.Status, &user.Role, &user.TokenVersion, &user.ShareApproximateLocation,
		&user.NotificationsEnabled, &user.AvailableToHelp, &user.AvailableLocationID, &user.LocationUpdatedAt, &lat, &lon, &user.SubjectHash, &user.DeletedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.AuthUser{}, domain.InvalidToken()
	}
	if err != nil {
		return domain.AuthUser{}, err
	}
	if lat != nil && lon != nil {
		user.ApproximateLocation = &domain.Point{Latitude: *lat, Longitude: *lon}
	}
	return user, nil
}

func (r *Users) FindByID(ctx context.Context, id int64) (domain.AuthUser, error) {
	return scanUser(r.pool.QueryRow(ctx, userQuery+`WHERE u.id=$1`, id))
}

type authUserRepository struct{ tx pgx.Tx }

func identityError(err error) error {
	var dbError *pgconn.PgError
	if errors.As(err, &dbError) && dbError.Code == "23505" && dbError.ConstraintName == "users_email_key" {
		return &domain.Error{Kind: domain.Conflict, Code: "IDENTITY_CONFLICT", Message: "Identity is already associated with another account."}
	}
	return err
}

func (r *authUserRepository) FindOrCreateGoogle(ctx context.Context, identity domain.GoogleIdentity, now time.Time) (domain.AuthUser, bool, error) {
	// Serialize same-subject registration, including retirement of an expired
	// tombstone. The HMAC is never restored onto the old user row.
	if _, err := r.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1,0))`, "identity:"+identity.SubjectHash); err != nil {
		return domain.AuthUser{}, false, err
	}
	if _, err := r.tx.Exec(ctx, `UPDATE users SET google_subject_hash=NULL WHERE google_subject_hash=$1 AND status='deleted' AND deleted_at<=$2`, identity.SubjectHash, now.Add(-domain.SubjectRetention)); err != nil {
		return domain.AuthUser{}, false, err
	}
	var id int64
	err := r.tx.QueryRow(ctx, `INSERT INTO users (google_subject_hash,email,created_at,updated_at)
		VALUES ($1,$2,$3,$3) ON CONFLICT (google_subject_hash) DO NOTHING RETURNING id`,
		identity.SubjectHash, identity.Email, now).Scan(&id)
	created := err == nil
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return domain.AuthUser{}, false, identityError(err)
	}
	user, err := scanUser(r.tx.QueryRow(ctx, userQuery+`WHERE u.google_subject_hash=$1 FOR UPDATE OF u`, identity.SubjectHash))
	return user, created, err
}

func (r *authUserRepository) UpdateEmail(ctx context.Context, id int64, email string, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE users SET email=$2,updated_at=$3 WHERE id=$1`, id, email, now)
	return identityError(err)
}

func (r *authUserRepository) GrantWelcome(ctx context.Context, id int64, now time.Time) error {
	result, err := r.tx.Exec(ctx, `INSERT INTO point_transactions (user_id,type,amount,created_at)
		VALUES ($1,'welcome_bonus',$2,$3) ON CONFLICT (user_id) WHERE type='welcome_bonus' DO NOTHING`, id, domain.WelcomePoints, now)
	if err != nil {
		return err
	}
	if result.RowsAffected() == 0 {
		return nil
	}
	_, err = r.tx.Exec(ctx, `UPDATE users SET point_balance=point_balance+$2,updated_at=$3 WHERE id=$1`, id, domain.WelcomePoints, now)
	return err
}

func (r *authUserRepository) LockByID(ctx context.Context, id int64) (domain.AuthUser, error) {
	return scanUser(r.tx.QueryRow(ctx, userQuery+`WHERE u.id=$1 FOR UPDATE OF u`, id))
}

func (r *authUserRepository) RevokeSessions(ctx context.Context, id int64, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE users SET token_version=token_version+1,updated_at=$2 WHERE id=$1`, id, now)
	return err
}
