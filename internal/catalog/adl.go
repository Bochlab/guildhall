//go:build adl

package catalog

import (
	"context"

	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/lrs"
)

// Registration runs f on the registration code, held, and keeps what f does: the ADL LMS test suite waives an AU and
// abandons a session, which no route of Guildhall does. Only the suite's test server is built with it (test/adl).
func (c *Catalog) Registration(ctx context.Context, code string, f func(context.Context, *cmi5.Registration) error) error {
	return c.pool.Tx(ctx, func(tx *db.Tx) error {
		var id int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM registrations WHERE code = $1", code).Scan(&id); err != nil {
			return err
		}
		h, err := c.hold(ctx, db.New(tx), id)
		if err != nil {
			return err
		}
		if err := f(ctx, h.Registration); err != nil {
			return err
		}
		return h.save(ctx)
	})
}

// SuiteXAPI answers a request of the ADL LRS conformance suite, whose credential reaches the registration code alone.
func (c *Catalog) SuiteXAPI(ctx context.Context, code, base string, req cmi5.Request) (a cmi5.Answer, err error) {
	err = c.pool.Tx(ctx, func(tx *db.Tx) error {
		ctx := db.InTx(ctx, tx)
		var id int64
		if err := tx.QueryRowContext(ctx, "SELECT id FROM registrations WHERE code = $1", code).Scan(&id); err != nil {
			return err
		}
		h, err := c.hold(ctx, db.New(tx), id)
		if err != nil {
			return err
		}
		a, err = cmi5.Serve(ctx, h.Suite(lrs.Statements{Pool: c.pool, Registration: id}, base), req)
		return err
	})
	return a, err
}
