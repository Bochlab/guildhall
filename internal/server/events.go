package server

import (
	"bytes"
	"encoding/json"
	"fmt"
	"hash/maphash"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/identity"
)

const (
	// maxStreams is how many event streams a person may have open at once: a browser has six connections for one address
	// over HTTP/1.1, and a page that is not shown closes its own.
	maxStreams = 10
	// maxWatched is how many answers one stream follows.
	maxWatched = 8
	// streamPause is how long a stream waits after a look that found news. It doubles with each look that found none, up
	// to maxPause: when many people work, most of what is written is not about this one.
	streamPause = time.Second
	maxPause    = 4 * time.Second
	// defaultStreamIdle is how often a stream with no news asks whether its login still lives, and rereadEvery how many of
	// those make it read everything again, for what changes by the clock alone.
	defaultStreamIdle = 15 * time.Second
	rereadEvery       = 4
)

// WithStreamIdle sets how often a stream with no news speaks, and how long a browser may take to accept what it says.
func WithStreamIdle(d time.Duration) Option { return func(s *Server) { s.streamIdle = d } }

// watched are the answers a page may follow with GET /api/events. They read the database only, never Ludus, and write
// nothing.
var watched = []string{
	"GET /api/learn/history/page", "GET /api/home", "GET /api/learn/simulations", "GET /api/learn/simulations/{id}", "GET /api/teach/simulations", "GET /api/teach/simulations/page", "GET /api/teach/simulations/{id}", "GET /api/teaching/active", "GET /api/teaching/counts", "GET /api/ranges", "GET /api/ranges/{id}", "GET /api/waiting", "GET /api/launched", "GET /api/people/page", "GET /api/people/{id}",
	"GET /api/assignments/page", "GET /api/ranges/page", "GET /api/courses/page", "GET /api/blueprints/page", "GET /api/teach", "GET /api/assignments/{id}", "GET /api/classes/{id}/progress", "GET /api/outside-ranges", "GET /api/settings/records",
	"GET /api/org", "GET /api/org/chart", "GET /api/org/people/{id}/profile", "GET /api/org/simulations", "GET /api/org/{id}", "GET /api/org/{id}/people/page", "GET /api/work-roles/{id}", "GET /api/work-roles/{id}/holders/page", "GET /api/learn/roles",
	"GET /api/learn/roles/{id}", "GET /api/work-roles/{id}/people/{person}/way", "GET /api/work-roles/{id}/skillbook", "GET /api/org/{id}/readiness", "GET /api/org/{id}/examples", "GET /api/org/{id}/standings/page", "GET /api/org/simulations/{id}/items",
	"GET /api/learn/courses/{slug}", "GET /api/reviews/{id}/{person}", "GET /api/forge/projects/{id}/progress",
}

// events tells a page when an answer it shows is another one now. It carries no data, only the path and the new
// answer's tag: the page reads it as it always does. What is asked goes through the whole server each time, as the
// login of this request, so nobody learns of a change in what they could not read. Nothing is read until something was
// written.
func (s *Server) events(w http.ResponseWriter, r *http.Request, p identity.Person) {
	paths := r.URL.Query()["on"]
	asks := map[string]*http.Request{}
	for _, path := range paths {
		u, err := url.ParseRequestURI(path)
		if err != nil || u.Host != "" {
			fail(w, http.StatusBadRequest, "this cannot be followed")
			return
		}
		ask := r.Clone(r.Context())
		ask.URL, ask.RequestURI = u, path
		// A query says which page of a list. Nothing else that is watched has one.
		if _, pattern := s.mux.Handler(ask); !slices.Contains(watched, pattern) || u.RawQuery != "" && !strings.HasSuffix(pattern, "/page") {
			fail(w, http.StatusBadRequest, "this cannot be followed")
			return
		}
		asks[path] = ask
	}
	if len(asks) == 0 || len(asks) > maxWatched {
		fail(w, http.StatusBadRequest, "follow between 1 and 8 answers")
		return
	}
	end, ok := s.openStream(w, r, p)
	if !ok {
		return
	}
	defer end()
	asked, err := s.session(r)
	if err != nil {
		return
	}
	tags := map[string]string{}
	pause, said := streamPause, time.Now()
	for idle := 0; ; {
		changed := s.ranges.Changed() // before the reads: what is written during them is news
		// With other rights it ends, and the browser asks again: what was refused before may be read now.
		if now, err := s.session(r); err != nil || now.IsAdmin != p.IsAdmin || now.IsInstructor != p.IsInstructor || now.IsAuthor != p.IsAuthor || now.Owner != asked.Owner || now.Trainer != asked.Trainer {
			return
		}
		msg := &bytes.Buffer{}
		for path, ask := range asks {
			if idle%rereadEvery != 0 {
				break
			}
			tag, ok := s.tagOf(ask)
			if !ok {
				return // the login or the page is gone
			}
			if tag != tags[path] {
				b, _ := json.Marshal(map[string]string{"path": path, "tag": tag})
				fmt.Fprintf(msg, "data: %s\n\n", b)
				tags[path] = tag
			}
			if tag == strconv.Itoa(http.StatusForbidden) {
				delete(asks, path) // every refusal goes to the audit: one is enough
			}
		}
		if pause = min(2*pause, maxPause); msg.Len() > 0 {
			pause = streamPause
		} else if time.Since(said) >= s.streamIdle {
			msg.WriteString(": still here\n\n") // so a proxy does not cut a quiet stream
		}
		if msg.Len() > 0 {
			said = time.Now()
			if !s.send(w, msg.Bytes()) {
				return
			}
		}
		select {
		case <-r.Context().Done():
			return
		case <-time.After(pause):
		}
		select {
		case <-r.Context().Done():
			return
		case <-changed:
			idle = 0
		case <-time.After(s.streamIdle):
			idle++
		}
	}
}

// tagOf is the tag of what ask is answered now, or its status when that is no 200. It is false once the login is gone.
// Two streams read at a time, so many open pages never take the database from the people who click.
func (s *Server) tagOf(ask *http.Request) (string, bool) {
	select {
	case s.looks <- struct{}{}:
		defer func() { <-s.looks }()
	case <-ask.Context().Done():
		return "", false
	}
	out := &unread{header: http.Header{}, status: http.StatusOK}
	s.inner.ServeHTTP(&answer{ResponseWriter: out}, ask.Clone(ask.Context()))
	if tag := out.header.Get("ETag"); tag != "" {
		return tag, true
	}
	return strconv.Itoa(out.status), out.status != http.StatusUnauthorized && ask.Context().Err() == nil
}

// unread is where an answer goes of which only the tag is wanted.
type unread struct {
	header http.Header
	status int // 200 to begin with, as for a handler that names none
}

func (u *unread) Header() http.Header         { return u.header }
func (u *unread) WriteHeader(code int)        { u.status = code }
func (u *unread) Write(b []byte) (int, error) { return len(b), nil }

var tagSeed = maphash.MakeSeed()

// tagged puts a tag on the answers of a watched route: another answer has another tag.
func tagged(h http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		out := &kept{unread: unread{header: w.Header(), status: http.StatusOK}}
		h.ServeHTTP(&answer{ResponseWriter: out}, r)
		if out.status == http.StatusOK {
			w.Header().Set("ETag", `"`+strconv.FormatUint(maphash.Bytes(tagSeed, out.body.Bytes()), 36)+`"`)
		}
		w.WriteHeader(out.status)
		_, _ = w.Write(out.body.Bytes())
	})
}

// kept is a whole answer.
type kept struct {
	unread
	body bytes.Buffer
}

func (k *kept) Write(b []byte) (int, error) { return k.body.Write(b) }

// openOf counts what each person has open.
type openOf struct {
	sync.Mutex // for the count alone: what comes after may wait on the database, or on a browser that takes nothing
	of         map[int64]int
}

// count adds n to what person has open, unless that would be more than most.
func (o *openOf) count(person int64, n, most int) bool {
	o.Lock()
	defer o.Unlock()
	if o.of[person]+n > most {
		return false
	}
	if o.of == nil {
		o.of = map[int64]int{}
	}
	if o.of[person] += n; o.of[person] == 0 {
		delete(o.of, person)
	}
	return true
}

// openStream begins an event stream of p, or says why there is none. The caller ends it.
func (s *Server) openStream(w http.ResponseWriter, r *http.Request, p identity.Person) (end func(), ok bool) {
	if !s.streams.count(p.ID, 1, maxStreams) {
		fail(w, http.StatusTooManyRequests, "too many pages of yours are open: close some")
		return nil, false
	}
	end = func() { s.streams.count(p.ID, -1, maxStreams) }
	// Asked once more: what the handler read on its way here took time, and once the headers are out no 401 can be.
	if _, ok := s.person(w, r); !ok {
		end()
		return nil, false
	}
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("X-Accel-Buffering", "no") // nginx would hold the events back
	w.WriteHeader(http.StatusOK)
	if !s.send(w, nil) {
		end()
		return nil, false
	}
	return end, true
}

// send writes b to a stream at once, and reports whether the browser took it: one that takes nothing holds no stream.
// The deadline is for this write alone, as over HTTP/2 one that passes later ends a stream that is merely quiet.
func (s *Server) send(w http.ResponseWriter, b []byte) bool {
	rc := http.NewResponseController(w)
	_ = rc.SetWriteDeadline(time.Now().Add(s.streamIdle))
	defer rc.SetWriteDeadline(time.Time{})
	_, err := w.Write(b)
	return err == nil && rc.Flush() == nil
}
