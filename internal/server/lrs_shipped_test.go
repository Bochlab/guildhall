//go:build !adl

package server_test

import (
	"reflect"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
)

// What the ADL suites are given (build tag adl) is not in Guildhall as it ships: no waiver or abandoning from outside, and
// no credential that writes to the record store as anyone likes.
func TestTheSuitesEntriesAreNotShipped(t *testing.T) {
	for _, x := range []struct {
		of     any
		method string
	}{{&catalog.Catalog{}, "SuiteXAPI"}, {&catalog.Catalog{}, "Registration"}, {&cmi5.Registration{}, "Suite"}} {
		if _, has := reflect.TypeOf(x.of).MethodByName(x.method); has {
			t.Errorf("%T has %s", x.of, x.method)
		}
	}
}
