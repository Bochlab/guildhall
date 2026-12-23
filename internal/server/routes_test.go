package server

import (
	"net/http"
	"strings"
	"testing"
)

// A route that does not say who may use it stops Guildhall at its start, and is never served.
func TestARouteWithoutAGuardIsRefused(t *testing.T) {
	t.Parallel()
	s := &Server{}
	if err := s.register(http.NewServeMux(), s.routes(nil)); err != nil {
		t.Fatal(err)
	}
	for _, who := range []*guard{nil, {}, {refusal: "only Admins can do this"}} {
		mux := http.NewServeMux()
		err := s.register(mux, []endpoint{{"GET /api/new", who, public(s.live)}})
		if err == nil || !strings.Contains(err.Error(), "GET /api/new does not say who may use it") {
			t.Errorf("guard %+v: %v", who, err)
		}
		r, _ := http.NewRequest("GET", "/api/new", nil)
		if _, pattern := mux.Handler(r); pattern != "" {
			t.Errorf("guard %+v: served as %s", who, pattern)
		}
	}
}
