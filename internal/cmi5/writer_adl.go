//go:build adl

package cmi5

import "context"

// Suite is what the ADL LRS conformance suite is given: the statements read finds and the documents of r, and to write
// them as an AU's session does, by the same judge and keep, but without cmi5's rules on what an AU may say. Only the
// suite's test server is built with it (test/adl): Guildhall itself gives nobody such a credential.
func (r *Registration) Suite(read Statements, base string) Access {
	return Access{Docs: r.Records, Read: read, Base: base, Write: func(ctx context.Context, sts []map[string]any, files []File) error {
		fresh, err := r.judge(ctx, sts, files, func(map[string]any) error { return nil })
		if err != nil {
			return err
		}
		return r.keep(ctx, fresh, Statement{AU: -1})
	}}
}
