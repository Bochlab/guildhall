package ranges

import (
	"errors"
	"testing"
)

// What a VM answers never ends Guildhall: a panic over it is that reading's error.
func TestAPanicOverAnAnswerIsAnError(t *testing.T) {
	if err := safely(t.Context(), func() { panic("a library's") }); !errors.Is(err, errUnreadable) {
		t.Fatal(err)
	}
	if err := safely(t.Context(), func() {}); err != nil {
		t.Fatal(err)
	}
}
