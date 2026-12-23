//go:build adl

package server_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"path"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/Bochlab/guildhall/internal/catalog"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/hosting"
)

// TestADLServer serves Guildhall for the ADL LMS test suite (test/adl/cmi5.sh) until it is told to stop. A second listener
// takes the suite's adapter's requests and does each as a person would, through Guildhall's API: an import is an Admin's
// release; a launch is a Trainee's, once the Admin approved and assigned the Course, and its URL
// is the publisher site's. Only the suite's own waive and abandon go to the Catalog.
func TestADLServer(t *testing.T) {
	a := newUnstartedApp(t)
	ln, err := net.Listen("tcp", "127.0.0.1:0") // a port for the publisher site, whose address Guildhall names
	if err != nil {
		t.Fatal(err)
	}
	a.deliveryListener = ln
	a.hosting = hosting.New("http://guildhall.invalid", "http://"+strings.Replace(ln.Addr().String(), "127.0.0.1", "localhost", 1))
	if !a.hosting.Ready() {
		t.Fatal(a.hosting.Reason())
	}
	a.start()
	admin := a.adminCookie()
	trainee := a.addPerson("trainee@example.com", false, false)
	id := a.personID(admin, "trainee@example.com")
	cat := catalog.New(a.pool, nil, nil)

	var mu sync.Mutex
	submitted := map[string]any{} // the Course version of each folder not launched yet
	n := 0
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, v any, err error) {
		if err != nil {
			http.Error(w, err.Error(), http.StatusInternalServerError)
			return
		}
		json.NewEncoder(w).Encode(v)
	}
	mux.HandleFunc("POST /courses", func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		name := path.Base(r.URL.Query().Get("file"))
		switch {
		case strings.HasSuffix(name, ".zip"):
			name = "cmi5.zip"
		case strings.HasSuffix(name, ".xml"):
			name = "cmi5.xml"
		}
		mu.Lock()
		defer mu.Unlock()
		n++
		folder := fmt.Sprintf("suite-%d", n)
		a.writeCourse(folder, map[string]string{name: string(b)})
		s := a.submitCourse(admin, folder)
		if s.status != 200 {
			http.Error(w, fmt.Sprint(s.body["error"]), http.StatusUnprocessableEntity)
			return
		}
		submitted[folder] = s.body["courseId"]
		answer(w, map[string]string{"id": folder}, nil)
	})
	mux.HandleFunc("POST /courses/{slug}/aus/{au}/launch", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Registration, LaunchMode string }
		json.NewDecoder(r.Body).Decode(&req)
		slug := r.PathValue("slug")
		au, _ := strconv.Atoi(r.PathValue("au"))
		mu.Lock()
		defer mu.Unlock()
		if version := submitted[slug]; version != nil {
			if s := a.approveCourse(admin, version); s.status != 200 {
				answer(w, nil, fmt.Errorf("approve: %d %v", s.status, s.body))
				return
			}
			if s := a.assign(admin, map[string]any{"kind": "course", "slug": slug, "personIds": []any{id}}); s.status != 201 {
				answer(w, nil, fmt.Errorf("assign: %d %v", s.status, s.body))
				return
			}
			delete(submitted, slug)
		}
		l := a.launchAU(trainee, slug, au, map[string]any{"mode": req.LaunchMode})
		if l.status != 201 {
			answer(w, nil, fmt.Errorf("launch: %d %v", l.status, l.body))
			return
		}
		// A person has one registration in a Course version, which must be the one the suite goes on with.
		var code string
		err := a.pool.QueryRowContext(r.Context(), "SELECT r.code FROM launches l JOIN registrations r ON r.id = l.registration_id WHERE l.id = $1",
			int64(l.body["id"].(float64))).Scan(&code)
		if err == nil && req.Registration != "" && req.Registration != code {
			err = fmt.Errorf("launched in registration %s, not %s", code, req.Registration)
		}
		answer(w, map[string]any{"url": l.body["url"]}, err)
	})
	mux.HandleFunc("POST /registrations/{code}/waive/{au}", func(w http.ResponseWriter, r *http.Request) {
		var req struct{ Reason string }
		json.NewDecoder(r.Body).Decode(&req)
		au, _ := strconv.Atoi(r.PathValue("au"))
		answer(w, map[string]any{}, cat.Registration(r.Context(), r.PathValue("code"), func(ctx context.Context, reg *cmi5.Registration) error {
			return reg.Waive(ctx, au, req.Reason)
		}))
	})
	mux.HandleFunc("POST /sessions/{id}/abandon", func(w http.ResponseWriter, r *http.Request) {
		var code string
		err := a.pool.QueryRowContext(r.Context(), "SELECT r.code FROM launches l JOIN registrations r ON r.id = l.registration_id WHERE strpos(l.session, $1) > 0",
			`"id":"`+r.PathValue("id")+`"`).Scan(&code)
		if err == nil {
			err = cat.Registration(r.Context(), code, func(ctx context.Context, reg *cmi5.Registration) error { return reg.Abandon(ctx) })
		}
		answer(w, map[string]any{}, err)
	})
	mux.HandleFunc("GET /xapi/statements", func(w http.ResponseWriter, r *http.Request) {
		rows, err := a.pool.QueryContext(r.Context(), `SELECT s.body FROM cmi5_statements s JOIN registrations r ON r.id = s.registration_id
			WHERE r.code = $1 ORDER BY s.seq`, r.URL.Query().Get("registration"))
		if err != nil {
			answer(w, nil, err)
			return
		}
		defer rows.Close()
		list := []json.RawMessage{}
		for rows.Next() {
			var b string
			if err := rows.Scan(&b); err != nil {
				answer(w, nil, err)
				return
			}
			list = append(list, json.RawMessage(b))
		}
		w.Header().Set("Content-Type", "application/json")
		answer(w, map[string]any{"statements": list}, rows.Err())
	})
	// The ADL LRS conformance suite (test/adl/lrs.sh): its credential reaches one registration of a Trainee's, made as any
	// is, by an Access only this build has. Everything behind it is the record store as Guildhall runs it.
	var code string
	const user, password = "suite", "suite"
	mux.HandleFunc("POST /lrs", func(w http.ResponseWriter, r *http.Request) {
		a.geoAssigned(admin, "trainee@example.com")
		l := a.launchAU(trainee, "geo", 0, map[string]any{"mode": "Normal"})
		if l.status != 201 {
			answer(w, nil, fmt.Errorf("launch: %d %v", l.status, l.body))
			return
		}
		err := a.pool.QueryRowContext(r.Context(), "SELECT code FROM registrations").Scan(&code)
		answer(w, map[string]string{"path": "/record-store"}, err)
	})
	mux.HandleFunc("/record-store/{resource...}", func(w http.ResponseWriter, r *http.Request) {
		resource := r.PathValue("resource")
		if err := cmi5.HTTP(w, r, resource, catalog.XAPIBody, func(req cmi5.Request) (cmi5.Answer, error) {
			u, p, _ := (&http.Request{Header: req.Header}).BasicAuth()
			if resource != "about" && (u != user || p != password) {
				return cmi5.Answer{}, &cmi5.Refusal{Status: 401, Rule: "no such credential"}
			}
			return cat.SuiteXAPI(r.Context(), code, "/record-store/", req)
		}); err != nil && !errors.As(err, new(*cmi5.Refusal)) {
			fmt.Println("record store:", err)
			http.Error(w, "internal error", 500)
		}
	})
	stop := make(chan struct{})
	mux.HandleFunc("POST /stop", func(http.ResponseWriter, *http.Request) { close(stop) })
	ctl := httptest.NewServer(mux)
	defer ctl.Close()
	fmt.Println("Guildhall adl serving", ctl.URL)
	<-stop
}
