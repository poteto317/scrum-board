package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"os"
	"sync"
	"testing"

	"github.com/go-sql-driver/mysql"
	"scrumboard/internal/mysqlconfig"
)

// sqlRecorder collects the SQL text a connection is asked to run.
type sqlRecorder struct {
	mu   sync.Mutex
	sqls []string
}

func (r *sqlRecorder) add(q string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sqls = append(r.sqls, q)
}

func (r *sqlRecorder) Reset() {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sqls = nil
}

func (r *sqlRecorder) Snapshot() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.sqls...)
}

// recordingConnector wraps a driver.Connector so every statement is recorded.
type recordingConnector struct {
	inner driver.Connector
	rec   *sqlRecorder
}

func (c recordingConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &recordingConn{inner: conn, rec: c.rec}, nil
}

func (c recordingConnector) Driver() driver.Driver { return c.inner.Driver() }

// recordingConn forwards to the driver's own connection. The MySQL driver's connection type is
// not exported, and embedding a driver.Conn would promote only Prepare/Close/Begin, so every
// optional interface the driver implements is forwarded by hand (database/sql would otherwise take
// another path than in production). Queries and prepares are recorded.
type recordingConn struct {
	inner driver.Conn
	rec   *sqlRecorder
}

func (c *recordingConn) Prepare(q string) (driver.Stmt, error) {
	c.rec.add(q)
	return c.inner.Prepare(q)
}
func (c *recordingConn) Close() error              { return c.inner.Close() }
func (c *recordingConn) Begin() (driver.Tx, error) { return c.inner.Begin() } //nolint:staticcheck // driver.Conn requires it

func (c *recordingConn) PrepareContext(ctx context.Context, q string) (driver.Stmt, error) {
	c.rec.add(q)
	if p, ok := c.inner.(driver.ConnPrepareContext); ok {
		return p.PrepareContext(ctx, q)
	}
	return c.inner.Prepare(q)
}

func (c *recordingConn) QueryContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Rows, error) {
	c.rec.add(q)
	if p, ok := c.inner.(driver.QueryerContext); ok {
		return p.QueryContext(ctx, q, args)
	}
	return nil, driver.ErrSkip
}

func (c *recordingConn) ExecContext(ctx context.Context, q string, args []driver.NamedValue) (driver.Result, error) {
	c.rec.add(q) // with InterpolateParams an Exec never reaches PrepareContext
	if p, ok := c.inner.(driver.ExecerContext); ok {
		return p.ExecContext(ctx, q, args)
	}
	return nil, driver.ErrSkip
}

func (c *recordingConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if p, ok := c.inner.(driver.ConnBeginTx); ok {
		return p.BeginTx(ctx, opts)
	}
	return c.inner.Begin() //nolint:staticcheck // fallback of the optional interface
}

func (c *recordingConn) ResetSession(ctx context.Context) error {
	if p, ok := c.inner.(driver.SessionResetter); ok {
		return p.ResetSession(ctx)
	}
	return nil
}

func (c *recordingConn) IsValid() bool {
	if p, ok := c.inner.(driver.Validator); ok {
		return p.IsValid()
	}
	return true
}

func (c *recordingConn) Ping(ctx context.Context) error {
	if p, ok := c.inner.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *recordingConn) CheckNamedValue(nv *driver.NamedValue) error {
	if p, ok := c.inner.(driver.NamedValueChecker); ok {
		return p.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

// recordingMySQLDB opens the disposable test database (the one mysqlTestDB resets) through the
// recording connector, with the production driver flags.
func recordingMySQLDB(t *testing.T) (*sql.DB, *sqlRecorder) {
	t.Helper()
	mysqlTestDB(t, "") // the skip when no DSN is set, the disposable-database guard, the reset and the seed
	cfg, err := mysql.ParseDSN(os.Getenv("KANBAN_TEST_DSN"))
	if err != nil {
		t.Fatal(err)
	}
	mysqlconfig.ApplyStandardDriverFlags(cfg)
	inner, err := mysql.NewConnector(cfg)
	if err != nil {
		t.Fatal(err)
	}
	rec := &sqlRecorder{}
	db := sql.OpenDB(recordingConnector{inner: inner, rec: rec})
	t.Cleanup(func() { db.Close() })
	return db, rec
}
