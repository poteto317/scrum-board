package kanban

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"sync"
	"testing"
)

// lockFakeConnector is a database/sql driver without a database: GET_LOCK answers 1 (0 when busy) and
// RELEASE_LOCK answers what the test sets (a value or an error). It counts the connections it
// opened and closed, to see whether the pool kept or dropped the one that held the lock.
type lockFakeConnector struct {
	mu         sync.Mutex
	opened     int
	closed     int
	busy       bool // GET_LOCK answers 0
	releaseVal int64
	releaseErr error
}

func (c *lockFakeConnector) Connect(context.Context) (driver.Conn, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.opened++
	return &lockFakeConn{c: c}, nil
}
func (c *lockFakeConnector) Driver() driver.Driver { return nil }
func (c *lockFakeConnector) counts() (opened, closed int) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.opened, c.closed
}

type lockFakeConn struct{ c *lockFakeConnector }

func (f *lockFakeConn) Prepare(string) (driver.Stmt, error) { return nil, errors.New("not supported") }
func (f *lockFakeConn) Begin() (driver.Tx, error)           { return nil, errors.New("not supported") }
func (f *lockFakeConn) Close() error {
	f.c.mu.Lock()
	f.c.closed++
	f.c.mu.Unlock()
	return nil
}
func (f *lockFakeConn) QueryContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Rows, error) {
	switch query {
	case `SELECT GET_LOCK(?, ?)`:
		if f.c.busy {
			return &lockFakeRows{val: 0}, nil
		}
		return &lockFakeRows{val: 1}, nil
	case `SELECT RELEASE_LOCK(?)`:
		f.c.mu.Lock()
		defer f.c.mu.Unlock()
		if f.c.releaseErr != nil {
			return nil, f.c.releaseErr
		}
		return &lockFakeRows{val: f.c.releaseVal}, nil
	}
	return nil, errors.New("unexpected query " + query)
}

type lockFakeRows struct {
	val  int64
	done bool
}

func (r *lockFakeRows) Columns() []string { return []string{"v"} }
func (r *lockFakeRows) Close() error      { return nil }
func (r *lockFakeRows) Next(dest []driver.Value) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dest[0] = r.val
	return nil
}

func TestAcquireNamedLockDropsConnectionWhenReleaseFails(t *testing.T) {
	cases := []struct {
		name        string
		val         int64
		err         error
		wantDropped bool
	}{
		{"released", 1, nil, false},
		{"lock not held (0)", 0, nil, true},
		{"unexpected value (2)", 2, nil, true},
		{"release query fails", 0, errors.New("connection lost"), true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := &lockFakeConnector{releaseVal: c.val, releaseErr: c.err}
			db := sql.OpenDB(fake)
			defer db.Close()
			db.SetMaxIdleConns(1)
			conn, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			release, err := acquireNamedLock(t.Context(), conn, "lock", 1)
			if err != nil {
				t.Fatal(err)
			}
			release()
			_ = conn.Close() // back to the pool, unless it was discarded
			again, err := db.Conn(t.Context())
			if err != nil {
				t.Fatal(err)
			}
			defer again.Close()
			opened, closed := fake.counts()
			if c.wantDropped && (opened != 2 || closed != 1) {
				t.Fatalf("connection went back to the pool: opened=%d closed=%d", opened, closed)
			}
			if !c.wantDropped && (opened != 1 || closed != 0) {
				t.Fatalf("connection was dropped: opened=%d closed=%d", opened, closed)
			}
		})
	}
}
