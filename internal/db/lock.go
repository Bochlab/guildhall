package db

import (
	"context"
	"errors"
	"net"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"time"
)

// ErrInUse is a database a running Guildhall serves from.
var ErrInUse = errors.New("another Guildhall is running on this database; one at a time may")

// lockName is held in the data directory by the Guildhall that serves from its SQLite file (Serve).
const lockName = "guildhall.lock"

// LockFile holds the file at path, made when it is not there, until unlock or the end of the process. Without wait it is
// ErrInUse while another holds it.
func LockFile(path string, wait bool) (unlock func(), err error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, err
	}
	how := syscall.LOCK_EX
	if !wait {
		how |= syscall.LOCK_NB
	}
	if err := syscall.Flock(int(f.Fd()), how); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return nil, ErrInUse
		}
		return nil, err
	}
	return func() { f.Close() }, nil
}

// Serve holds the database for this process alone: claims and jobs are kept in memory on the strength of it. While
// another process holds it, Serve is ErrInUse, or with waiting looks again every second and calls waiting at first and
// then every minute. One that was killed holds it no more. On Postgres the hold is on the one connection that writes, so
// when it ends, as when Postgres restarts or fails over, this process writes nothing more: no other connection may take
// its place, and lost is called, as the process must end then. Postgres lets go of a host that was cut off after half a
// minute.
func (d *DB) Serve(ctx context.Context, waiting func(), lost func(error)) (release func(), err error) {
	for n := 0; ; n++ {
		if release, err = d.serve(ctx, lost); waiting == nil || !errors.Is(err, ErrInUse) {
			return release, err
		}
		if n%60 == 0 {
			waiting()
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Second):
		}
	}
}

// hold is what a process that serves from a Postgres has: lost is called once, when it is gone.
type hold struct {
	once sync.Once
	lost func(error)
}

// errLost answers every write after that.
var errLost = errors.New("the hold on the database is lost, so this Guildhall writes nothing more and ends")

// lose is called before a connection to write is made. While the process serves, that one would come in the place of the
// connection that has the hold, which is gone: another process may serve by now.
func (h *hold) lose() error {
	if h == nil {
		return nil
	}
	h.once.Do(func() { go h.lost(errLost) })
	return errLost
}

// dial connects to Postgres so that a connection cut off is found out in about 10 seconds, idle or waiting for an
// answer: well before Postgres gives the hold to another. TCP_USER_TIMEOUT, for what was sent and never received, is Linux's; elsewhere it takes the system's time.
var dial = (&net.Dialer{
	KeepAliveConfig: net.KeepAliveConfig{Enable: true, Idle: 5 * time.Second, Interval: 2 * time.Second, Count: 3},
	Control: func(_, _ string, c syscall.RawConn) error {
		return c.Control(func(fd uintptr) {
			if runtime.GOOS == "linux" {
				const userTimeout = 0x12
				_ = syscall.SetsockoptInt(int(fd), syscall.IPPROTO_TCP, userTimeout, 10_000)
			}
		})
	},
}).DialContext

func (d *DB) serve(ctx context.Context, lost func(error)) (release func(), err error) {
	if !d.postgres {
		return LockFile(filepath.Join(d.dir, lockName), false)
	}
	c, err := d.write.Conn(ctx)
	if err != nil {
		return nil, err
	}
	defer c.Close() // back to the pool, where it stays
	// How Postgres notices a host that died with its connection open: idle, or with an answer on its way. And how long one
	// statement may hold up all other writes, and a stop: when Postgres ends it, the connection and the hold stay.
	if _, err := c.ExecContext(ctx, "SET tcp_keepalives_idle = 10; SET tcp_keepalives_interval = 5; SET tcp_keepalives_count = 4; SET tcp_user_timeout = 30000; "+
		"SET lock_timeout = '10s'; SET statement_timeout = '30s'"); err != nil {
		return nil, err
	}
	var got bool
	if err := c.QueryRowContext(ctx, "SELECT pg_try_advisory_lock(7483, 1)").Scan(&got); err != nil {
		return nil, err
	} else if !got {
		return nil, ErrInUse
	}
	d.hold.Store(&hold{lost: lost})
	ctx, stop := context.WithCancel(context.WithoutCancel(ctx))
	done := make(chan struct{})
	go func() { // a loss shows at the next write; this is that write while there is none
		defer close(done)
		for {
			select {
			case <-ctx.Done():
				return
			case <-time.After(2 * time.Second):
			}
			if _, err := d.write.ExecContext(context.WithoutCancel(ctx), "SELECT 1"); err != nil && d.hold.Load().lose() != nil {
				return
			}
		}
	}()
	return func() {
		stop()
		<-done
		if c, err := d.write.Conn(context.Background()); err == nil { // none when the hold is lost
			_, _ = c.ExecContext(context.Background(), "SELECT pg_advisory_unlock(7483, 1)")
			c.Close()
		}
		d.hold.Store(nil)
	}, nil
}
