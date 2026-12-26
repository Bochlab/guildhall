package ludus

import (
	"io"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// Ludus says a VM is off that is on when one Range is read twice at the same moment. Another Range need not wait.
func TestARangeIsReadOnceAtATime(t *testing.T) {
	var all atomic.Int32
	var most sync.Map
	both := make(chan struct{})
	of := map[string]*atomic.Int32{"a": {}, "b": {}}
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := r.URL.Query().Get("rangeID")
		if of[id].Add(1) > 1 {
			most.Store(id, true)
		}
		if all.Add(1) == 2 {
			close(both) // a and b are read together
		}
		select {
		case <-both:
		case <-time.After(3 * time.Second):
			t.Error("the read of one Range waits for that of another")
		}
		time.Sleep(5 * time.Millisecond)
		of[id].Add(-1)
		io.WriteString(w, `{"rangeID": "`+id+`"}`)
	}))
	defer s.Close()
	l := &link{url: s.URL, key: "k", http: s.Client()}
	l.settled.Store(true)
	c := &Client{link: l}
	var wg sync.WaitGroup
	for range 4 {
		for id := range of {
			wg.Go(func() {
				if _, err := c.GetRange(t.Context(), "owner", id); err != nil {
					t.Error(err)
				}
			})
		}
	}
	wg.Wait()
	most.Range(func(id, _ any) bool { t.Errorf("%v was read twice at once", id); return true })
}
