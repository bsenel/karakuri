package command

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/spf13/cobra"

	"github.com/bsenel/karakuri/internal/feature/migrate"
)

// migrateCmd: `krk migrate --from <driver:dsn> --to <driver:dsn>`.
// Migration runs locally (it shells out to the storage layer, not the
// karakuri server) so a fresh Postgres can be populated before the server
// is pointed at it. Operates on a stopped server: source DB must be quiescent.
func migrateCmd() *cobra.Command {
	var from, to string
	var batch int
	cmd := &cobra.Command{
		Use:   "migrate",
		Short: "Migrate Karakuri data between database backends (SQLite ↔ PostgreSQL)",
		Long: `Copies every table from a source DSN to a target DSN. Both DSNs are
specified as "<driver>:<dsn>" pairs, where <driver> is sqlite or postgres.

It runs locally, not through the server: stop the server first so the
source is not written to while it is copied.

The target should be an empty database. Missing tables are created and
rows are only inserted: rows already in the target stay, and one with the
same ID as a source row makes the copy fail. A failed copy is not rolled
back. A JSON report of the rows copied per table is printed when it
finishes.`,
		Example: `  # Move a local SQLite database to PostgreSQL
  krk migrate \
    --from "sqlite:./karakuri.db" \
    --to   "postgres:postgres://karakuri:secret@localhost:5432/karakuri?sslmode=disable"

  # Move back to SQLite, copying 1000 rows at a time
  krk migrate \
    --from "postgres:postgres://karakuri:secret@localhost:5432/karakuri?sslmode=disable" \
    --to   "sqlite:./karakuri.db" \
    --batch 1000`,
		RunE: func(_ *cobra.Command, _ []string) error {
			fromDriver, fromDSN, err := parseDSN(from)
			if err != nil {
				return fmt.Errorf("--from: %w", err)
			}
			toDriver, toDSN, err := parseDSN(to)
			if err != nil {
				return fmt.Errorf("--to: %w", err)
			}
			if sameDatabase(fromDriver, fromDSN, toDriver, toDSN) {
				// The DSN is not repeated: a postgres one can hold a password.
				return fmt.Errorf("--from and --to are the same database; give --to another one, e.g. --to sqlite:./copy.db")
			}
			report, err := migrate.Run(context.Background(), migrate.Plan{
				FromDriver: fromDriver, FromDSN: fromDSN,
				ToDriver: toDriver, ToDSN: toDSN,
				BatchSize: batch,
			})
			if err != nil {
				return fmt.Errorf("migrate: %w\nCheck that the --from and --to DSNs are reachable and that the server is stopped, then run migrate again\nA failed copy can leave rows behind, so start again with an empty target database; do not empty the source", err)
			}
			out, _ := json.MarshalIndent(report, "", "  ")
			_, _ = os.Stdout.Write(out)
			_, _ = os.Stdout.WriteString("\n")
			return nil
		},
	}
	cmd.Flags().StringVar(&from, "from", "", "Source DSN as <driver>:<dsn>, e.g. sqlite:./karakuri.db (required)")
	cmd.Flags().StringVar(&to, "to", "", "Target DSN as <driver>:<dsn>, e.g. postgres:postgres://… (required)")
	cmd.Flags().IntVar(&batch, "batch", 200, "Rows read from the source and inserted into the target per batch; 0 or less uses 200")
	_ = cmd.MarkFlagRequired("from")
	_ = cmd.MarkFlagRequired("to")
	return cmd
}

// sameDatabase reports whether both DSNs name one database. Two names of one
// sqlite file count as one; postgres DSNs are compared as written.
func sameDatabase(fromDriver, fromDSN, toDriver, toDSN string) bool {
	if fromDriver != toDriver {
		return false
	}
	if fromDriver != "sqlite" {
		return fromDSN == toDSN
	}
	// An in-memory database has no file, so its DSN is not reduced to a path.
	if inMemory(fromDSN) || inMemory(toDSN) {
		return filepath.Clean(fromDSN) == filepath.Clean(toDSN)
	}
	from, to := sqlitePath(fromDSN), sqlitePath(toDSN)
	// The names are compared first: they also cover a file not yet created.
	if from == to {
		return true
	}
	fromInfo, fromErr := os.Stat(from)
	toInfo, toErr := os.Stat(to)
	return fromErr == nil && toErr == nil && os.SameFile(fromInfo, toInfo)
}

func inMemory(dsn string) bool {
	return strings.Contains(dsn, ":memory:") || strings.Contains(dsn, "mode=memory")
}

// sqlitePath is the file a sqlite DSN names, without "file:" and the query.
func sqlitePath(dsn string) string {
	path, _, _ := strings.Cut(strings.TrimPrefix(dsn, "file:"), "?")
	return filepath.Clean(path)
}

// parseDSN splits "<driver>:<dsn>" — the dsn part may itself contain colons
// (postgres URIs do), so we split on the first colon only.
func parseDSN(s string) (string, string, error) {
	driver, dsn, ok := strings.Cut(s, ":")
	if !ok || driver == "" || dsn == "" {
		return "", "", fmt.Errorf("expected <driver>:<dsn>, got %q; put the driver first, e.g. sqlite:./karakuri.db or postgres:postgres://user:pass@localhost:5432/karakuri", s)
	}
	if driver != "sqlite" && driver != "postgres" {
		return "", "", fmt.Errorf("driver %q is not supported; use sqlite or postgres, e.g. sqlite:./karakuri.db or postgres:postgres://user:pass@localhost:5432/karakuri", driver)
	}
	return driver, dsn, nil
}
