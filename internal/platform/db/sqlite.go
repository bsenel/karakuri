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
func sqliteDSN(dsn string) string {
	sep := "?"
	if strings.Contains(dsn, "?") {
		sep = "&"
	}
	q := url.Values{}
	q.Add("_pragma", "busy_timeout("+sqliteBusyTimeoutMillis+")")
	q.Add("_pragma", "journal_mode(WAL)")
	q.Set("_txlock", "immediate")
	return dsn + sep + q.Encode()
}

func sqliteDialector(dsn string) gorm.Dialector {
	return sqlite.Open(sqliteDSN(dsn))
}
