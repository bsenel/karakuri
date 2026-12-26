package storage_test

// EB-003: an audit row is an instant, whatever zone it was stamped in. SQLite
// compares datetimes as text, so a row stored with another zone's offset is
// selected, ordered and pruned by its digits. These rows go through
// SaveToolEvent (or are written in the form it left behind), never through
// UpdateColumn with a UTC time, which hides the defect.

import (
	"context"
	"slices"
	"testing"
	"time"

	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"gorm.io/gorm"
)

var (
	zoneEast = time.FixedZone("east", 2*60*60)
	zoneWest = time.FixedZone("west", -8*60*60)
)

func saveEventsAt(t *testing.T, s *storage.GORMStorage, rows []windowRow) {
	t.Helper()
	for _, r := range rows {
		err := s.SaveToolEvent(context.Background(), storage.ToolEvent{
			ID: r.id, ObjectiveID: "obj-1", Kind: storage.ToolEventExecute, Success: true, CreatedAt: r.at,
		})
		if err != nil {
			t.Fatalf("save %s: %v", r.id, err)
		}
	}
}

func TestListToolEventsWindowSelectsRowsSavedInOtherZonesByInstant(t *testing.T) {
	s := newStore(t)
	from := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	to := from.Add(6 * time.Hour)
	var rows []windowRow
	for _, zone := range []*time.Location{zoneEast, zoneWest} {
		name := zone.String()
		rows = append(rows,
			windowRow{name + "-before-from", from.Add(-time.Minute).In(zone)},
			windowRow{name + "-after-from", from.Add(time.Minute).In(zone)},
			windowRow{name + "-before-to", to.Add(-time.Minute).In(zone)},
			windowRow{name + "-after-to", to.Add(time.Minute).In(zone)},
		)
	}
	saveEventsAt(t, s, rows)

	got := windowIDs(t, s, storage.ToolEventFilter{CreatedAtSince: &from, CreatedAtBefore: &to})
	slices.Sort(got)
	want := []string{"east-after-from", "east-before-to", "west-after-from", "west-before-to"}
	if !slices.Equal(got, want) {
		t.Errorf("window rows = %v, want %v", got, want)
	}
}

func TestListToolEventsOldestFirstOrdersRowsSavedInOtherZonesByInstant(t *testing.T) {
	s := newStore(t)
	base := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	saveEventsAt(t, s, []windowRow{
		{"first", base.In(zoneEast)},
		{"second", base.Add(time.Hour).In(zoneWest)},
		{"third", base.Add(2 * time.Hour)},
		{"fourth", base.Add(3 * time.Hour).In(zoneEast)},
		{"fifth", base.Add(4 * time.Hour).In(zoneWest)},
	})

	got := windowIDs(t, s, storage.ToolEventFilter{OldestFirst: true})
	want := []string{"first", "second", "third", "fourth", "fifth"}
	if !slices.Equal(got, want) {
		t.Errorf("oldest first = %v, want %v", got, want)
	}
}

// Most writers leave CreatedAt zero and the insert stamps it in the host's
// zone. time.Local is set here so that this fails on a UTC host too. It is
// process-wide, so this test must not run in parallel.
func TestListToolEventsWindowFindsRowStampedOnAHostOutsideUTC(t *testing.T) {
	for _, zone := range []*time.Location{zoneEast, zoneWest} {
		t.Run(zone.String(), func(t *testing.T) {
			local := time.Local
			time.Local = zone
			t.Cleanup(func() { time.Local = local })

			s := newStore(t)
			from := time.Now().UTC().Add(-5 * time.Minute)
			to := from.Add(10 * time.Minute)
			saveEventsAt(t, s, []windowRow{{id: "stamped-on-insert"}})

			got := windowIDs(t, s, storage.ToolEventFilter{CreatedAtSince: &from, CreatedAtBefore: &to})
			if want := []string{"stamped-on-insert"}; !slices.Equal(got, want) {
				t.Errorf("rows within five minutes of now = %v, want %v", got, want)
			}
		})
	}
}

// Retention compares the same column: a row newer than the cutoff must survive
// and an older one must go, whatever zone each was saved in.
func TestDeleteToolEventsBeforePrunesRowsSavedInOtherZonesByInstant(t *testing.T) {
	s := newStore(t)
	cutoff := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	saveEventsAt(t, s, []windowRow{
		{"older-east", cutoff.Add(-time.Hour).In(zoneEast)},
		{"older-west", cutoff.Add(-time.Hour).In(zoneWest)},
		{"newer-east", cutoff.Add(time.Hour).In(zoneEast)},
		{"newer-west", cutoff.Add(time.Hour).In(zoneWest)},
	})

	n, err := s.DeleteToolEventsBefore(context.Background(), cutoff)
	if err != nil {
		t.Fatalf("delete: %v", err)
	}
	if n != 2 {
		t.Errorf("deleted = %d, want 2", n)
	}
	got := windowIDs(t, s, storage.ToolEventFilter{})
	slices.Sort(got)
	if want := []string{"newer-east", "newer-west"}; !slices.Equal(got, want) {
		t.Errorf("rows left = %v, want %v", got, want)
	}
}

// storedCreatedAt is the text of every row's created_at, keyed by id.
func storedCreatedAt(t *testing.T, db *gorm.DB) map[string]string {
	t.Helper()
	var rows []struct{ ID, Raw string }
	if err := db.Raw("SELECT id, CAST(created_at AS TEXT) AS raw FROM tool_events").Scan(&rows).Error; err != nil {
		t.Fatalf("read the stored text: %v", err)
	}
	out := make(map[string]string, len(rows))
	for _, r := range rows {
		out[r.ID] = r.Raw
	}
	return out
}

// A live database already holds rows stamped with the host's offset. The text
// below is what the SQLite driver stored for a non-UTC time.Time when these
// tests were written: nine fraction digits at most, trailing zeros dropped,
// then the offset.
func TestMigrationsLeaveRowsStoredWithAnOffsetSelectableByInstant(t *testing.T) {
	ctx := context.Background()
	s, db := newStoreWithDB(t)
	from := time.Date(2026, 4, 1, 12, 0, 0, 0, time.UTC)
	to := from.Add(6 * time.Hour)
	rows := []struct {
		id, stored string
		at         time.Time
	}{
		{"east-before-from", "2026-04-01 13:59:59.999999999+02:00", from.Add(-time.Nanosecond)},
		{"east-inside", "2026-04-01 14:00:00.123456789+02:00", from.Add(123456789 * time.Nanosecond)},
		{"east-after-to", "2026-04-01 20:01:00+02:00", to.Add(time.Minute)},
		{"west-before-from", "2026-04-01 03:59:00-08:00", from.Add(-time.Minute)},
		{"west-inside", "2026-04-01 09:59:59.5-08:00", to.Add(-500 * time.Millisecond)},
		{"west-after-to", "2026-04-01 10:00:00-08:00", to},
		{"utc-inside", "2026-04-01 13:00:00+00:00", from.Add(time.Hour)},
	}
	for _, r := range rows {
		err := db.Exec("INSERT INTO tool_events (id, objective_id, kind, created_at) VALUES (?, ?, ?, ?)",
			r.id, "obj-1", storage.ToolEventExecute, r.stored).Error
		if err != nil {
			t.Fatalf("insert %s: %v", r.id, err)
		}
	}

	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}

	got := windowIDs(t, s, storage.ToolEventFilter{CreatedAtSince: &from, CreatedAtBefore: &to, OldestFirst: true})
	if want := []string{"east-inside", "utc-inside", "west-inside"}; !slices.Equal(got, want) {
		t.Errorf("window rows = %v, want %v", got, want)
	}
	for _, r := range rows {
		e, err := s.GetToolEvent(ctx, r.id)
		if err != nil {
			t.Fatalf("get %s: %v", r.id, err)
		}
		if !e.CreatedAt.Equal(r.at) {
			t.Errorf("%s: instant = %s, want %s", r.id, e.CreatedAt.UTC().Format(time.RFC3339Nano), r.at.Format(time.RFC3339Nano))
		}
	}

	once := storedCreatedAt(t, db)
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate again: %v", err)
	}
	twice := storedCreatedAt(t, db)
	for id, raw := range once {
		if twice[id] != raw {
			t.Errorf("%s: second migration changed created_at from %q to %q", id, raw, twice[id])
		}
	}
}
