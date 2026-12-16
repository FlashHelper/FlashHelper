package postgres

import (
	"context"
	"errors"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type profileRepository struct{ authUserRepository }

func (r *profileRepository) Save(ctx context.Context, u domain.AuthUser, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE users SET nickname=$2,real_name=$3,display_identity=$4,home_campus=$5,
		share_approximate_location=$6,notifications_enabled=$7,available_to_help=$8,
		available_location_id=$9,location_updated_at=$10,updated_at=$11 WHERE id=$1`,
		u.ID, u.Nickname, u.RealName, u.DisplayIdentity, u.HomeCampus, u.ShareApproximateLocation,
		u.NotificationsEnabled, u.AvailableToHelp, u.AvailableLocationID, u.LocationUpdatedAt, now)
	return err
}

type Locations struct{ pool *pgxpool.Pool }

func NewLocations(pool *pgxpool.Pool) *Locations { return &Locations{pool: pool} }

const locationColumns = `id,code,campus,name,latitude,longitude,active`

func scanLocation(row pgx.Row) (domain.Location, error) {
	var l domain.Location
	err := row.Scan(&l.ID, &l.Code, &l.Campus, &l.Name, &l.Position.Latitude, &l.Position.Longitude, &l.Active)
	return l, err
}

func (r *Locations) ListActive(ctx context.Context, campus, query string) ([]domain.Location, error) {
	// strpos treats % and _ as literal search text, not SQL wildcards.
	rows, err := r.pool.Query(ctx, `SELECT `+locationColumns+` FROM locations
		WHERE active AND campus=$1 AND strpos(lower(name),lower($2))>0 ORDER BY name,id`, campus, query)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := make([]domain.Location, 0)
	for rows.Next() {
		l, err := scanLocation(rows)
		if err != nil {
			return nil, err
		}
		result = append(result, l)
	}
	return result, rows.Err()
}

type catalogRepository struct{ tx pgx.Tx }

func (r *catalogRepository) FindActiveByID(ctx context.Context, id int64) (domain.Location, error) {
	l, err := scanLocation(r.tx.QueryRow(ctx, `SELECT `+locationColumns+` FROM locations WHERE id=$1 AND active FOR SHARE`, id))
	if errors.Is(err, pgx.ErrNoRows) {
		return domain.Location{}, domain.InvalidProfile("Select an existing active catalog location.")
	}
	return l, err
}

func (r *catalogRepository) LockForImport(ctx context.Context) error {
	// Rare operator imports serialize with profile writes. Lock users first,
	// then catalog, so invalidation cannot miss a concurrent location selection.
	_, err := r.tx.Exec(ctx, `LOCK TABLE users IN EXCLUSIVE MODE; LOCK TABLE locations IN SHARE ROW EXCLUSIVE MODE`)
	return err
}

func (r *catalogRepository) Upsert(ctx context.Context, l domain.Location, now time.Time) error {
	_, err := r.tx.Exec(ctx, `INSERT INTO locations (code,campus,name,latitude,longitude,active,created_at,updated_at)
		VALUES ($1,$2,$3,$4,$5,$6,$7,$7) ON CONFLICT (code) DO UPDATE SET
		campus=excluded.campus,name=excluded.name,latitude=excluded.latitude,longitude=excluded.longitude,
		active=excluded.active,updated_at=excluded.updated_at
		WHERE (locations.campus,locations.name,locations.latitude,locations.longitude,locations.active)
		IS DISTINCT FROM (excluded.campus,excluded.name,excluded.latitude,excluded.longitude,excluded.active)`,
		l.Code, l.Campus, l.Name, l.Position.Latitude, l.Position.Longitude, l.Active, now)
	return err
}

func (r *catalogRepository) ClearInactiveAvailability(ctx context.Context, now time.Time) error {
	_, err := r.tx.Exec(ctx, `UPDATE users SET available_to_help=false,available_location_id=NULL,
		location_updated_at=NULL,updated_at=$1 WHERE available_location_id IN (SELECT id FROM locations WHERE NOT active)`, now)
	return err
}
