package postgres

import (
	"context"
	"strings"
	"time"

	"FlashHelper/internal/domain"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Operands are fixed SQL expressions/placeholders supplied only by adapters.
func centroidDistanceSQL(lat, lon string) string {
	return `round((6371000.0*2*asin(sqrt(least(1.0,greatest(0.0,power(sin(radians(l.latitude-` + lat + `)/2),2)+cos(radians(` + lat + `))*cos(radians(l.latitude))*power(sin(radians(l.longitude-` + lon + `)/2),2))))))::numeric,9)::float8`
}

type QueryLookup struct{ pool *pgxpool.Pool }

func NewQueryLookup(pool *pgxpool.Pool) *QueryLookup { return &QueryLookup{pool: pool} }
func (r *QueryLookup) Reference(ctx context.Context, id int64) (domain.Location, error) {
	l, err := scanLocation(r.pool.QueryRow(ctx, `SELECT `+locationColumns+` FROM locations WHERE id=$1 AND active`, id))
	if err == pgx.ErrNoRows {
		return l, domain.InvalidProfile("Select an existing active reference location.")
	}
	return l, err
}

// Only trusted scope branches contribute SQL. Every caller value is bound.
func requestScopeSQL(f domain.RequestFilter) string {
	switch f.Scope {
	case "requested":
		return `r.requester_id=q.actor_id`
	case "helped":
		return `EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.helper_id=q.actor_id AND a.withdrawn_at IS NULL)`
	default:
		return `r.requester_id<>q.actor_id AND EXISTS(SELECT 1 FROM users owner WHERE owner.id=r.requester_id AND owner.status='active') AND l.campus=q.campus AND ` + centroidDistanceSQL("q.latitude", "q.longitude") + `<=q.radius`
	}
}

const queryInputSQL = `SELECT $1::bigint AS actor_id,$2::text AS campus,$3::float8 AS latitude,$4::float8 AS longitude,
	$5::text AS category,$6::text AS status,$7::timestamptz AS now,$8::float8 AS radius`

func queryFilterArgs(actor int64, f domain.RequestFilter, ref domain.Location, now time.Time) []any {
	return []any{actor, f.Campus, ref.Position.Latitude, ref.Position.Longitude, f.Category, f.Status, now, domain.NearbyRadiusMeters}
}

func expiredOwnersSQL(f domain.RequestFilter) string {
	return `WITH parameters AS (` + queryInputSQL + `) SELECT DISTINCT r.requester_id FROM requests r JOIN locations l ON l.id=r.location_id CROSS JOIN parameters q WHERE ` + requestScopeSQL(f) + `
		AND (q.campus='' OR l.campus=q.campus) AND (q.category='' OR r.category=q.category) AND r.status='open' AND r.expires_at<=q.now
		AND NOT EXISTS(SELECT 1 FROM request_assignments a WHERE a.request_id=r.id AND a.withdrawn_at IS NULL)
		AND NOT EXISTS(SELECT 1 FROM reports p WHERE p.request_id=r.id AND p.blocks_settlement AND p.status IN('open','under_review'))
		ORDER BY r.requester_id`
}

func readOwnerIDs(rows pgx.Rows) ([]int64, error) {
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
func (r *QueryLookup) ExpiredOwners(ctx context.Context, actor int64, f domain.RequestFilter, ref domain.Location, now time.Time) ([]int64, error) {
	rows, err := r.pool.Query(ctx, expiredOwnersSQL(f), queryFilterArgs(actor, f, ref, now)...)
	if err != nil {
		return nil, err
	}
	return readOwnerIDs(rows)
}

type queryRepository struct{ tx pgx.Tx }

func (r *queryRepository) ExpiredOwners(ctx context.Context, actor int64, f domain.RequestFilter, ref domain.Location, now time.Time) ([]int64, error) {
	rows, err := r.tx.Query(ctx, expiredOwnersSQL(f), queryFilterArgs(actor, f, ref, now)...)
	if err != nil {
		return nil, err
	}
	return readOwnerIDs(rows)
}

// A single count+page query also returns total when OFFSET produces no items.
// The first nullable page column is always its ID; nil scan destinations skip
// the remainder of the dummy row without inventing a resource with ID zero.
func emptyPage(rows pgx.Rows) (int, bool, error) {
	if rows.RawValues()[1] != nil {
		return 0, false, nil
	}
	var total int
	dest := make([]any, len(rows.FieldDescriptions()))
	dest[0] = &total
	err := rows.Scan(dest...)
	return total, true, err
}

type pageRow struct {
	row      pgx.Row
	total    *int
	distance **float64
}

func (r pageRow) Scan(dest ...any) error {
	args := append([]any{r.total}, dest...)
	if r.distance != nil {
		args = append(args, r.distance)
	}
	return r.row.Scan(args...)
}

func (r *queryRepository) ListRequests(ctx context.Context, actor int64, f domain.RequestFilter, ref domain.Location, now time.Time) (domain.RequestList, error) {
	distance, order := "NULL::float8", "r.created_at DESC,r.id DESC"
	where := requestScopeSQL(f) + ` AND (q.campus='' OR l.campus=q.campus) AND (q.category='' OR r.category=q.category) AND (q.status='' OR r.status=q.status)`
	if f.Scope == "nearby" {
		distance = centroidDistanceSQL("q.latitude", "q.longitude")
		order = "distance_m ASC,r.created_at DESC,r.id DESC"
		where += ` AND r.status='open' AND r.expires_at>q.now`
	}
	// Column aliases in the page CTE keep the existing request scanner reusable.
	columnNames := []string{"id", "requester_id", "title", "description", "category", "estimated_minutes", "meeting_details", "status", "input_hash", "client_key", "created_at", "expires_at", "accepted_at", "helper_meeting_details", "assignment_ended_at", "helper_done_at", "completed_at", "closed_at", "disputed_from_status", "notified_helper_count", "location_id", "location_code", "campus", "location_name", "latitude", "longitude", "location_active", "nickname", "real_name", "display_identity", "requester_status", "rating_average", "rating_count", "helper_id", "helper_nickname", "helper_real_name", "helper_display_identity", "helper_status", "helper_rating_average", "helper_rating_count", "distance_m"}
	query := `WITH parameters AS (` + queryInputSQL + `),filtered AS MATERIALIZED (SELECT r.id,r.created_at,` + distance + ` AS distance_m FROM requests r JOIN locations l ON l.id=r.location_id CROSS JOIN parameters q WHERE ` + where + `),
		paged AS (SELECT r.id,r.created_at,r.distance_m FROM filtered r ORDER BY ` + order + ` LIMIT $9 OFFSET $10),
		page_data(` + strings.Join(columnNames, ",") + `) AS (SELECT ` + requestColumns + `,paged.distance_m ` + requestJoins + ` JOIN paged ON paged.id=r.id),
		total AS(SELECT count(*) AS count FROM filtered)
		SELECT total.count,page_data.* FROM total LEFT JOIN page_data ON true ORDER BY page_data.distance_m ASC NULLS LAST,page_data.created_at DESC,page_data.id DESC`
	args := append(queryFilterArgs(actor, f, ref, now), f.Page.Limit, f.Page.Offset)
	rows, err := r.tx.Query(ctx, query, args...)
	if err != nil {
		return domain.RequestList{}, err
	}
	defer rows.Close()
	result := domain.RequestList{Items: make([]domain.HelpRequest, 0)}
	for rows.Next() {
		total, empty, err := emptyPage(rows)
		if err != nil {
			return result, err
		}
		if empty {
			result.Total = total
			continue
		}
		var distance *float64
		item, _, err := scanRequest(pageRow{row: rows, total: &result.Total, distance: &distance})
		if err != nil {
			return result, err
		}
		item.DistanceMeters = distance
		result.Items = append(result.Items, item)
	}
	return result, rows.Err()
}

func (r *queryRepository) Wallet(ctx context.Context, actor int64, page domain.Page) (domain.PointsWallet, error) {
	var result domain.PointsWallet
	err := r.tx.QueryRow(ctx, `SELECT u.point_balance,count(p.id)FILTER(WHERE p.type='help_completed'),count(p.id)FILTER(WHERE p.type='request_created'),count(p.id)
		FROM users u LEFT JOIN point_transactions p ON p.user_id=u.id WHERE u.id=$1 GROUP BY u.id`, actor).Scan(&result.Balance, &result.HelpedCount, &result.RequestedCount, &result.TotalTransactions)
	if err != nil {
		return result, err
	}
	rows, err := r.tx.Query(ctx, `SELECT id,request_id,type,amount,created_at FROM point_transactions WHERE user_id=$1 ORDER BY created_at DESC,id DESC LIMIT $2 OFFSET $3`, actor, page.Limit, page.Offset)
	if err != nil {
		return result, err
	}
	defer rows.Close()
	result.Transactions = make([]domain.PointTransaction, 0)
	for rows.Next() {
		var p domain.PointTransaction
		if err := rows.Scan(&p.ID, &p.RequestID, &p.Type, &p.Amount, &p.CreatedAt); err != nil {
			return result, err
		}
		result.Transactions = append(result.Transactions, p)
	}
	return result, rows.Err()
}

func (r *queryRepository) Contacts(ctx context.Context, actor int64, page domain.Page) (domain.ContactList, error) {
	rows, err := r.tx.Query(ctx, `WITH related AS (
		SELECT CASE WHEN r.requester_id=$1 THEN a.helper_id ELSE r.requester_id END AS peer,a.accepted_at FROM request_assignments a JOIN requests r ON r.id=a.request_id
		WHERE r.requester_id=$1 OR a.helper_id=$1),
		peers AS(SELECT peer,max(accepted_at)AS latest FROM related WHERE peer<>$1 GROUP BY peer),
		paged AS(SELECT * FROM peers ORDER BY latest DESC,peer DESC LIMIT $2 OFFSET $3),
		total AS(SELECT count(*)AS count FROM peers)
		SELECT total.count,u.id,u.nickname,u.real_name,u.display_identity,u.status,ratings.average,ratings.count
		FROM total LEFT JOIN paged ON true LEFT JOIN users u ON u.id=paged.peer
		LEFT JOIN LATERAL(SELECT avg(rating)::float8 AS average,count(*)AS count FROM reviews WHERE reviewee_id=u.id)ratings ON true
		ORDER BY paged.latest DESC,paged.peer DESC`, actor, page.Limit, page.Offset)
	if err != nil {
		return domain.ContactList{}, err
	}
	defer rows.Close()
	result := domain.ContactList{Items: make([]domain.PublicUser, 0)}
	for rows.Next() {
		total, empty, err := emptyPage(rows)
		if err != nil {
			return result, err
		}
		if empty {
			result.Total = total
			continue
		}
		var user domain.AuthUser
		var avg *float64
		var count int
		if err := rows.Scan(&result.Total, &user.ID, &user.Nickname, &user.RealName, &user.DisplayIdentity, &user.Status, &avg, &count); err != nil {
			return result, err
		}
		result.Items = append(result.Items, domain.PublicUser{ID: user.ID, DisplayName: user.DisplayName(), Deleted: user.Status == "deleted", RatingAverage: avg, RatingCount: count})
	}
	return result, rows.Err()
}
