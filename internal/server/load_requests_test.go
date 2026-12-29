package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

type loadTransport func(*http.Request) (*http.Response, error)

func (f loadTransport) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

type brokenClose struct{ io.Reader }

func (brokenClose) Close() error { return errors.New("close failed") }

func TestLoadCountsOnlyCompleteAnswers(t *testing.T) {
	s := newLoadStats()
	for _, tc := range []struct {
		status int
		body   io.ReadCloser
		err    error
	}{
		{0, nil, context.DeadlineExceeded},
		{0, nil, errors.New("connection refused")},
		{503, io.NopCloser(strings.NewReader("no")), nil},
		{200, io.NopCloser(strings.NewReader("x")), nil},
		{200, brokenClose{strings.NewReader("ok")}, nil},
		{200, io.NopCloser(strings.NewReader("ok")), nil},
	} {
		client := &http.Client{Transport: loadTransport(func(*http.Request) (*http.Response, error) {
			if tc.err != nil {
				return nil, tc.err
			}
			return &http.Response{StatusCode: tc.status, Body: tc.body, ContentLength: 2}, nil
		})}
		s.request(client, "http://example.test", "/probe", "", nil)
	}
	if s.attempts != 6 || s.completed != 1 || s.bytes != 2 || len(s.times["GET /probe"]) != 1 ||
		s.timeouts != 1 || s.short != 1 || !maps.Equal(s.status, map[int]int{503: 1, 200: 3}) ||
		!maps.Equal(s.failed, map[string]int{"send": 2, "status": 1, "read": 1, "close": 1}) {
		t.Fatalf("incorrect request accounting: %+v", s)
	}
}

// One outcome per attempt. Status, timeouts and short bodies are independent
// observations, so a 200 with an incomplete body is visible in both places.
type loadStats struct {
	mu                                   sync.Mutex
	attempts, completed, timeouts, short int
	bytes                                int64
	status                               map[int]int
	failed                               map[string]int
	times                                map[string][]time.Duration
}

func newLoadStats() *loadStats {
	return &loadStats{status: map[int]int{}, failed: map[string]int{}, times: map[string][]time.Duration{}}
}

func (s *loadStats) request(client *http.Client, base, path, cookie string, data any) ([]byte, string, bool) {
	method, want := "GET", 200
	var body io.Reader
	if data != nil {
		method, want = "POST", 204
		b, err := json.Marshal(data)
		if err != nil {
			panic(err)
		} // only fixed test payloads
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, base+path, body)
	if err != nil {
		panic(err)
	}
	req.Header.Set("Cookie", cookie)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	start := time.Now()
	res, err := client.Do(req)
	var b []byte
	var tag string
	var short bool
	stage := "send"
	if err == nil {
		tag = res.Header.Get("ETag")
		var readErr error
		b, readErr = io.ReadAll(res.Body)
		closeErr := res.Body.Close()
		short = errors.Is(readErr, io.ErrUnexpectedEOF) || res.ContentLength >= 0 && int64(len(b)) < res.ContentLength
		switch {
		case readErr != nil || short:
			stage, err = "read", readErr
		case closeErr != nil:
			stage, err = "close", closeErr
		case res.StatusCode != want:
			stage = "status"
		default:
			stage = ""
		}
	}
	elapsed := time.Since(start)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.attempts++
	if res != nil {
		s.status[res.StatusCode]++
	}
	if short {
		s.short++
	}
	if os.IsTimeout(err) {
		s.timeouts++
	}
	if stage != "" {
		s.failed[stage]++
		return nil, "", false
	}
	s.completed++
	s.bytes += int64(len(b))
	key := method + " " + path
	s.times[key] = append(s.times[key], elapsed)
	return b, tag, true
}

func (s *loadStats) report(t *testing.T, seconds float64) {
	t.Helper()
	t.Logf("HTTP attempts=%d completed=%d (%.1f/s, %.2f MB) status=%v failures=%v timeouts=%d short=%d", s.attempts, s.completed, float64(s.completed)/seconds, float64(s.bytes)/1e6, s.status, s.failed, s.timeouts, s.short)
	if s.completed != s.attempts {
		t.Error("incomplete load run")
	}
	for _, key := range slices.Sorted(maps.Keys(s.times)) {
		d := s.times[key]
		slices.Sort(d)
		percentile := func(p int) time.Duration { return d[(len(d)*p-1)/100].Round(time.Microsecond) }
		t.Logf("%s n=%d p50=%s p95=%s p99=%s max=%s", key, len(d), percentile(50), percentile(95), percentile(99), percentile(100))
	}
}
