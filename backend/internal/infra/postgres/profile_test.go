package postgres

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"FlashHelper/internal/domain"
	"FlashHelper/internal/usecase"
)

func profileValue[T any](v T) *T { return &v }

func TestIntegrationProfileCatalogAndInvalidation(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	now := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	tx := NewTransactions(pool)
	catalog := usecase.NewCatalog(tx, clock)
	entries := []domain.Location{
		{Code: "H2", Campus: domain.CampusDongHoa, Name: "Tòa H2", Position: domain.Point{Latitude: 10.880698, Longitude: 106.805107}, Active: true},
		{Code: "H3", Campus: domain.CampusDongHoa, Name: "Tòa H3", Position: domain.Point{Latitude: 10.881214, Longitude: 106.805437}, Active: false},
	}
	if err := catalog.Import(ctx, entries); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM locations WHERE code='H2'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	now = now.Add(time.Minute)
	if err := catalog.Import(ctx, entries); err != nil {
		t.Fatal(err)
	}
	var count int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM locations`).Scan(&count); err != nil || count != 2 {
		t.Fatalf("repeat import duplicated data: %d %v", count, err)
	}
	var originalID int64
	var updated time.Time
	if err := pool.QueryRow(ctx, `SELECT id,updated_at FROM locations WHERE code='H2'`).Scan(&originalID, &updated); err != nil || originalID != id || !updated.Equal(now.Add(-time.Minute)) {
		t.Fatalf("unchanged import mutated stable entry: %v", err)
	}
	reader := NewLocations(pool)
	items, err := reader.ListActive(ctx, domain.CampusDongHoa, "h2")
	if err != nil || len(items) != 1 || items[0].ID != id {
		t.Fatalf("case-insensitive name search: %+v %v", items, err)
	}
	for _, query := range []string{"H3", "%", "_"} {
		items, err := reader.ListActive(ctx, domain.CampusDongHoa, query)
		if err != nil || len(items) != 0 {
			t.Fatalf("inactive/wildcard query %q: %+v %v", query, items, err)
		}
	}
	profiles := usecase.NewProfiles(NewUsers(pool), reader, tx, clock)
	user, err := profiles.Patch(ctx, domain.Session{UserID: 1}, domain.ProfilePatch{Nickname: profileValue("Nickname"), RealName: profileValue("Private Name"),
		HomeCampus: profileValue(domain.CampusDongHoa), ShareApproximateLocation: profileValue(true), AvailableToHelp: profileValue(true), LocationSupplied: true, LocationID: &id})
	if err != nil || !user.ProfileCompleted() || user.ApproximateLocation == nil || user.ApproximateLocation.Latitude != 10.880698 {
		t.Fatalf("profile selection: %+v %v", user, err)
	}
	selectedAt := *user.LocationUpdatedAt
	now = now.Add(time.Minute)
	user, err = profiles.Patch(ctx, domain.Session{UserID: 1}, domain.ProfilePatch{NotificationsEnabled: profileValue(false)})
	if err != nil || user.Nickname == nil || *user.Nickname != "Nickname" || user.NotificationsEnabled || !user.LocationUpdatedAt.Equal(selectedAt) {
		t.Fatalf("partial patch overwrote unrelated fields: %+v %v", user, err)
	}
	var inactiveID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM locations WHERE code='H3'`).Scan(&inactiveID); err != nil {
		t.Fatal(err)
	}
	for _, badID := range []int64{inactiveID, domain.MaxID} {
		if _, err := profiles.Patch(ctx, domain.Session{UserID: 1}, domain.ProfilePatch{Nickname: profileValue("Should roll back"), LocationSupplied: true, LocationID: &badID}); err == nil {
			t.Fatal("inactive/missing location accepted")
		}
	}
	user, err = profiles.Get(ctx, domain.Session{UserID: 1})
	if err != nil || *user.Nickname != "Nickname" {
		t.Fatal("failed patch was persisted")
	}
	// Concurrent changes must read the latest locked row, preserving both fields.
	var wg sync.WaitGroup
	failures := make(chan error, 2)
	for _, patch := range []domain.ProfilePatch{{Nickname: profileValue("Concurrent")}, {NotificationsEnabled: profileValue(true)}} {
		wg.Go(func() { _, err := profiles.Patch(ctx, domain.Session{UserID: 1}, patch); failures <- err })
	}
	wg.Wait()
	close(failures)
	for err := range failures {
		if err != nil {
			t.Fatal(err)
		}
	}
	user, err = profiles.Get(ctx, domain.Session{UserID: 1})
	if err != nil || *user.Nickname != "Concurrent" || !user.NotificationsEnabled {
		t.Fatal("concurrent partial patch lost an update")
	}
	if _, err := pool.Exec(ctx, `INSERT INTO requests (requester_id,location_id,title,meeting_details,client_key,input_hash)
		VALUES (1,$1,'Test','Private','catalog-retention','hash')`, id); err != nil {
		t.Fatal(err)
	}
	entries[0].Active = false
	if err := catalog.Import(ctx, entries[:1]); err != nil {
		t.Fatal(err)
	}
	user, err = profiles.Get(ctx, domain.Session{UserID: 1})
	if err != nil || user.AvailableToHelp || user.AvailableLocationID != nil || user.LocationUpdatedAt != nil || user.ApproximateLocation != nil {
		t.Fatal("inactive selection retained availability/location")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM requests WHERE location_id=$1 AND status='open'`, id).Scan(&count); err != nil || count != 1 {
		t.Fatal("invalidation changed request/history")
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM locations`).Scan(&count); err != nil || count != 2 {
		t.Fatal("omitted catalog entry was deleted")
	}
	// Failed import must roll back preceding inserts and availability cleanup.
	abort := errors.New("abort import")
	err = tx.WithinTransaction(ctx, func(repos usecase.Repositories) error {
		if err := repos.Catalog.LockForImport(ctx); err != nil {
			return err
		}
		l := entries[0]
		l.Code = "rollback"
		if err := repos.Catalog.Upsert(ctx, l, now); err != nil {
			return err
		}
		return abort
	})
	if !errors.Is(err, abort) {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM locations WHERE code='rollback'`).Scan(&count); err != nil || count != 0 {
		t.Fatal("failed import partially committed")
	}
}

func TestIntegrationCatalogImportWithConcurrentProfile(t *testing.T) {
	pool := integrationPool(t)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	tx := NewTransactions(pool)
	catalog := usecase.NewCatalog(tx, time.Now)
	l := domain.Location{Code: "H2", Campus: domain.CampusDongHoa, Name: "H2", Position: domain.Point{Latitude: 10, Longitude: 106}, Active: true}
	if err := catalog.Import(ctx, []domain.Location{l}); err != nil {
		t.Fatal(err)
	}
	var id int64
	if err := pool.QueryRow(ctx, `SELECT id FROM locations WHERE code='H2'`).Scan(&id); err != nil {
		t.Fatal(err)
	}
	profiles := usecase.NewProfiles(NewUsers(pool), NewLocations(pool), tx, time.Now)
	for range 10 {
		if err := catalog.Import(ctx, []domain.Location{l}); err != nil {
			t.Fatal(err)
		}
		start := make(chan struct{})
		results := make(chan error, 2)
		go func() {
			<-start
			_, err := profiles.Patch(ctx, domain.Session{UserID: 1}, domain.ProfilePatch{ShareApproximateLocation: profileValue(true), AvailableToHelp: profileValue(true), LocationSupplied: true, LocationID: &id})
			results <- err
		}()
		go func() {
			<-start
			inactive := l
			inactive.Active = false
			results <- catalog.Import(ctx, []domain.Location{inactive})
		}()
		close(start)
		for range 2 {
			err := <-results
			var business *domain.Error
			if err != nil && (!errors.As(err, &business) || business.Kind != domain.InvalidInput) {
				t.Fatalf("concurrent profile/import: %v", err)
			}
		}
		var remaining int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM users WHERE available_to_help OR available_location_id IS NOT NULL OR location_updated_at IS NOT NULL`).Scan(&remaining); err != nil || remaining != 0 {
			t.Fatal("invalidation missed concurrent selection")
		}
	}
}
