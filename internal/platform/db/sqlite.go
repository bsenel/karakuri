package db

import (
	"net/url"
	"strings"

	"github.com/glebarez/sqlite"
	"gorm.io/gorm"
)

// sqliteBusyTimeoutMillis is how long a writer waits for the lock before
// SQLITE_BUSY surfaces (EB-010).
const sqliteBusyTimeoutMillis = "5000"

// sqliteDSN adds the settings that keep a file database usable under
// concurrent writers: WAL so a reader does not block a writer, a busy timeout
// so a writer queues instead of failing, and immediate transactions so the
// lock is taken at BEGIN rather than upgraded at the first write, which is
// where SQLITE_BUSY strands a connection mid-transaction.
//
// It also asks for synchronous(NORMAL): in WAL mode the database is then synced
// at checkpoints and not at each commit (EB-028), at the price that a power cut
// can lose the last commits. A caller's own synchronous pragma is left alone,
// because the driver applies pragmas in order and one added here would win.
func sqliteDSN(dsn string) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout("+sqliteBusyTimeoutMillis+")")
	q.Add("_pragma", "journal_mode(WAL)")
	if !setsSynchronous(dsn) {
		q.Add("_pragma", "synchronous(NORMAL)")
	}
	q.Set("_txlock", "immediate")
	return dsn + sep + q.Encode()
}

// setsSynchronous reports whether the DSN carries a synchronous pragma of its
// own, as synchronous(X) or synchronous=X in any case.
func setsSynchronous(dsn string) bool {
	_, query, _ := strings.Cut(dsn, "?")
	// A malformed query is the driver's to reject when it opens the DSN.
	values, _ := url.ParseQuery(query)
	for _, pragma := range values["_pragma"] {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(pragma)), "synchronous") {
			return true
		}
	}
	return false
}

func sqliteDialector(dsn string) gorm.Dialector {
	return sqlite.Open(sqliteDSN(dsn))
}
