package db

import (
	"context"
)

type txKey struct{}

// InTx returns ctx carrying tx: the reads made with Or under it use that transaction, so code that holds a
// transaction can call code that reads.
func InTx(ctx context.Context, tx *Tx) context.Context {
	return context.WithValue(ctx, txKey{}, tx)
}

// TxOf is the transaction ctx carries (InTx), or nil.
func TxOf(ctx context.Context) *Tx {
	tx, _ := ctx.Value(txKey{}).(*Tx)
	return tx
}

// Or is the queries of the transaction ctx carries (InTx), else of d.
func Or(ctx context.Context, d DBTX) *Queries {
	if tx := TxOf(ctx); tx != nil {
		return New(tx)
	}
	return New(d)
}

// all runs each in turn, until one fails.
func all(ctx context.Context, each ...func(context.Context) error) error {
	for _, f := range each {
		if err := f(ctx); err != nil {
			return err
		}
	}
	return nil
}

// ForgetLudusServer drops what Guildhall knew of a Ludus server it no longer works with, where it has no Range. In a Tx.
// address is where the new one is.
func (q *Queries) ForgetLudusServer(ctx context.Context, address string, at Time) error {
	if err := q.forgetEndpoint(ctx, address); err != nil {
		return err
	}
	if err := q.forgetBindings(ctx, at); err != nil {
		return err
	}
	return all(ctx, q.forgetKeysShown, q.forgetReceipts, q.forgetOutside, q.forgetInstalled, q.forgetUsers)
}

// ClearLudusUser ends a person's Ludus binding, with what Guildhall knew of that Ludus user: its receipts and a shown key.
// In a Tx.
func (q *Queries) ClearLudusUser(ctx context.Context, id int64, at Time) error {
	if err := q.clearReceipts(ctx, id); err != nil {
		return err
	}
	if err := q.clearKeyShown(ctx, id); err != nil {
		return err
	}
	if err := q.clearBinding(ctx, clearBindingParams{ID: id, At: at}); err != nil {
		return err
	}
	return q.clearUser(ctx, id)
}
