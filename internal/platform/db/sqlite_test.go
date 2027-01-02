package db

import (
	"path/filepath"
	"testing"

	"gorm.io/gorm"
)

// The values PRAGMA synchronous reads back as.
const (
	syncOff    = 0
	syncNormal = 1
	syncFull   = 2
)

// openFile opens a throwaway file database through Open, with query appended
// to its path as the caller's own DSN settings.
func openFile(t *testing.T, query string) *gorm.DB {
	t.Helper()
	g, err := Open("sqlite", filepath.Join(t.TempDir(), "test.db")+query)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	sqlDB, err := g.DB()
	if err != nil {
		t.Fatalf("sql db: %v", err)
	}
	t.Cleanup(func() {
		if err := sqlDB.Close(); err != nil {
			t.Errorf("close: %v", err)
		}
	})
	return g
}

func pragma[T any](t *testing.T, g *gorm.DB, name string) T {
	t.Helper()
	var v T
	if err := g.Raw("PRAGMA " + name).Row().Scan(&v); err != nil {
		t.Fatalf("PRAGMA %s: %v", name, err)
	}
	return v
}

func TestOpenSQLiteSyncsNormalByDefault(t *testing.T) {
	g := openFile(t, "")
	if got := pragma[int](t, g, "synchronous"); got != syncNormal {
		t.Errorf("synchronous = %d, want %d (NORMAL)", got, syncNormal)
	}
	if got := pragma[string](t, g, "journal_mode"); got != "wal" {
		t.Errorf("journal_mode = %q, want wal", got)
	}
}

func TestOpenSQLiteKeepsTheCallersSync(t *testing.T) {
	for _, tc := range []struct {
		query string
		want  int
	}{
		{"?_pragma=synchronous(OFF)", syncOff},
		{"?_pragma=synchronous(FULL)", syncFull},
		{"?_pragma=synchronous=OFF", syncOff},
		{"?_pragma=SYNCHRONOUS(OFF)", syncOff},
	} {
		t.Run(tc.query, func(t *testing.T) {
			g := openFile(t, tc.query)
			if got := pragma[int](t, g, "synchronous"); got != tc.want {
				t.Errorf("synchronous = %d, want %d", got, tc.want)
			}
		})
	}
}

func TestOpenSQLiteSyncsNormalBesideAnotherPragma(t *testing.T) {
	g := openFile(t, "?_pragma=foreign_keys(1)")
	if got := pragma[int](t, g, "synchronous"); got != syncNormal {
		t.Errorf("synchronous = %d, want %d (NORMAL)", got, syncNormal)
	}
	if got := pragma[int](t, g, "foreign_keys"); got != 1 {
		t.Errorf("foreign_keys = %d, want the caller's 1", got)
	}
}

func TestOpenSQLiteKeepsItsOtherSettings(t *testing.T) {
	for _, query := range []string{"", "?_pragma=synchronous(OFF)"} {
		t.Run("query "+query, func(t *testing.T) {
			g := openFile(t, query)
			if got := pragma[int](t, g, "busy_timeout"); got != 5000 {
				t.Errorf("busy_timeout = %d, want 5000", got)
			}
			if got := pragma[string](t, g, "journal_mode"); got != "wal" {
				t.Errorf("journal_mode = %q, want wal", got)
			}
		})
	}
}
