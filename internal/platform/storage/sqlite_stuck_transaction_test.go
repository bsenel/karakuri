package storage_test

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/bsenel/karakuri/internal/core/container"
	platformdb "github.com/bsenel/karakuri/internal/platform/db"
	"github.com/bsenel/karakuri/internal/platform/storage"
	"gorm.io/gorm"
)

// EB-010: on the deployment, one SQLite connection stayed inside a transaction
// and every later BEGIN failed with "cannot start a transaction within a
// transaction" until a restart; SQLITE_BUSY preceded it under concurrent
// writers. These tests open a real file through platformdb.Open, the
// constructor production uses, and must hold after the fix in the next slice.

const stuckDeadline = 10 * time.Second

func openStuckStore(t *testing.T) (*storage.GORMStorage, *gorm.DB) {
	t.Helper()
	db, err := platformdb.Open("sqlite", filepath.Join(t.TempDir(), "karakuri.db"))
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	if err := platformdb.RunMigrations(db, ""); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(func() {
		if sqlDB, err := db.DB(); err == nil {
			_ = sqlDB.Close()
		}
	})
	return storage.NewGORMStorage(db), db
}

func stuckScopes(id string) container.ResourceScopes {
	return container.ResourceScopes{
		ResourceType: "objective",
		ResourceID:   id,
		Direct:       []string{"team:a"},
		All:          []string{"team:a", "org:x"},
	}
}

// requireUsable fails unless a write and a read both succeed on a fresh
// context within the deadline.
func requireUsable(t *testing.T, s *storage.GORMStorage, id string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), stuckDeadline)
	defer cancel()
	if err := s.PutResourceScopes(ctx, stuckScopes(id)); err != nil {
		t.Fatalf("write after abandoned transaction: %v", err)
	}
	got, err := s.GetResourceScopes(ctx, "objective", id)
	if err != nil {
		t.Fatalf("read after abandoned transaction: %v", err)
	}
	if len(got.All) != 2 {
		t.Fatalf("read back %d labels, want 2", len(got.All))
	}
}

// A context cancelled after BEGIN, inside PutResourceScopes' transaction (the
// only explicit Transaction( call under internal/, gorm_storage.go), must not
// leave the connection inside it.
func TestSQLiteUsableAfterContextCancelledMidTransaction(t *testing.T) {
	s, db := openStuckStore(t)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	hook := "test:cancel_mid_transaction"
	if err := db.Callback().Create().Before("gorm:create").Register(hook, func(tx *gorm.DB) {
		cancel()
	}); err != nil {
		t.Fatalf("register hook: %v", err)
	}
	// Either outcome is tolerated: the point is the state afterwards.
	_ = s.PutResourceScopes(ctx, stuckScopes("cancelled"))
	if err := db.Callback().Create().Remove(hook); err != nil {
		t.Fatalf("remove hook: %v", err)
	}

	for i := 0; i < 20; i++ {
		requireUsable(t, s, fmt.Sprintf("after-cancel-%d", i))
	}
}

// A panic between BEGIN and COMMIT must roll back, not strand the connection.
func TestSQLiteUsableAfterPanicMidTransaction(t *testing.T) {
	s, db := openStuckStore(t)

	hook := "test:panic_mid_transaction"
	if err := db.Callback().Create().Before("gorm:create").Register(hook, func(tx *gorm.DB) {
		panic("abandoned mid-transaction")
	}); err != nil {
		t.Fatalf("register hook: %v", err)
	}
	func() {
		defer func() { _ = recover() }()
		ctx, cancel := context.WithTimeout(context.Background(), stuckDeadline)
		defer cancel()
		_ = s.PutResourceScopes(ctx, stuckScopes("panicked"))
	}()
	if err := db.Callback().Create().Remove(hook); err != nil {
		t.Fatalf("remove hook: %v", err)
	}

	for i := 0; i < 20; i++ {
		requireUsable(t, s, fmt.Sprintf("after-panic-%d", i))
	}
}

// Deadlines that expire while writers queue are the long-pass shape: many
// writes abandoned by their context, then ordinary traffic must still work.
func TestSQLiteUsableAfterManyAbandonedWrites(t *testing.T) {
	s, _ := openStuckStore(t)

	var wg sync.WaitGroup
	for w := 0; w < 8; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				ctx, cancel := context.WithTimeout(context.Background(), time.Duration(i%3+1)*time.Millisecond)
				_ = s.PutResourceScopes(ctx, stuckScopes(fmt.Sprintf("abandoned-%d-%d", w, i)))
				cancel()
			}
		}(w)
	}
	wg.Wait()

	for i := 0; i < 20; i++ {
		requireUsable(t, s, fmt.Sprintf("after-abandoned-%d", i))
	}
}

// N writers, M writes each, while one reader holds a result set open. Under a
// rollback journal an open read blocks the writers' commit with SQLITE_BUSY.
func TestSQLiteConcurrentWritersWithOpenReader(t *testing.T) {
	s, db := openStuckStore(t)
	const writers, perWriter = 8, 20

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	for i := 0; i < 50; i++ {
		if err := s.PutResourceScopes(ctx, stuckScopes(fmt.Sprintf("seed-%d", i))); err != nil {
			t.Fatalf("seed: %v", err)
		}
	}

	rows, err := db.WithContext(ctx).Raw("SELECT resource_id FROM resource_scopes").Rows()
	if err != nil {
		t.Fatalf("open reader: %v", err)
	}
	if !rows.Next() {
		_ = rows.Close()
		t.Fatalf("reader saw no rows")
	}
	readerDone := make(chan struct{})
	go func() {
		defer close(readerDone)
		select {
		case <-time.After(2 * time.Second):
		case <-ctx.Done():
		}
		_ = rows.Close()
	}()

	errs := make(chan error, writers*perWriter)
	var wg sync.WaitGroup
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < perWriter; i++ {
				if err := s.PutResourceScopes(ctx, stuckScopes(fmt.Sprintf("w%d-%d", w, i))); err != nil {
					errs <- err
				}
			}
		}(w)
	}
	wg.Wait()
	<-readerDone
	close(errs)

	busy := 0
	for err := range errs {
		if strings.Contains(err.Error(), "SQLITE_BUSY") || strings.Contains(err.Error(), "database is locked") {
			busy++
		}
		t.Errorf("write failed: %v", err)
	}
	if busy > 0 {
		t.Errorf("%d of %d writes hit SQLITE_BUSY", busy, writers*perWriter)
	}
}

// Pins the settings the next slice (the fix) will apply in platformdb.Open:
// a busy handler so a writer waits instead of failing, and WAL so a reader
// does not block a writer. Written before the fix on purpose.
func TestSQLiteOpenedWithBusyTimeoutAndWAL(t *testing.T) {
	_, db := openStuckStore(t)

	var busy int
	if err := db.Raw("PRAGMA busy_timeout").Scan(&busy).Error; err != nil {
		t.Fatalf("read busy_timeout: %v", err)
	}
	if busy <= 0 {
		t.Errorf("busy_timeout = %d, want > 0", busy)
	}
	var mode string
	if err := db.Raw("PRAGMA journal_mode").Scan(&mode).Error; err != nil {
		t.Fatalf("read journal_mode: %v", err)
	}
	if !strings.EqualFold(mode, "wal") {
		t.Errorf("journal_mode = %q, want wal", mode)
	}
}
