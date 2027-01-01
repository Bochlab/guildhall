package server

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/Bochlab/guildhall/internal/identity"
	"github.com/Bochlab/guildhall/internal/mcp"
)

// smallCall is what an agent's request may hold without a slot: more than any but a save of many files.
const smallCall = 64 << 10

// WithCallWait sets how long a large request of an agent may take to arrive.
func WithCallWait(d time.Duration) Option { return func(s *Server) { s.callWait = d } }

// mcp answers a person's own AI agent. Each request a tool makes goes through withKeys again with the same key, so a
// tool opens nothing a key does not, is limited and audited as the same request from anywhere is, and stops when the
// key ends in the middle.
func (s *Server) mcp(w http.ResponseWriter, r *http.Request, _ identity.Person) {
	key, ok := keyed(r)
	if !ok { // a login is a browser's, which any page in it could use
		fail(w, http.StatusUnauthorized, "agents use an API key, which you make on your Profile")
		return
	}
	// Agents send no Origin. The check for all routes lets a page through whose name was pointed at this server.
	if from := r.Header.Get("Origin"); from != "" && from != s.origin {
		fail(w, http.StatusForbidden, "cross-origin request refused")
		return
	}
	if r.ContentLength < 0 || r.ContentLength > smallCall {
		release, ok := slot(w, s.calls)
		if !ok {
			return
		}
		defer release()
		// It holds 1 MB at most, so one that arrives slowly gives its slot to another soon. The deadline goes once it is
		// here: when it passed later, the server would take the client for gone and end the call.
		rc := http.NewResponseController(w)
		_ = rc.SetReadDeadline(time.Now().Add(s.callWait))
		body, err := io.ReadAll(io.LimitReader(r.Body, mcp.MaxBody+1))
		if errors.Is(err, os.ErrDeadlineExceeded) {
			fail(w, http.StatusRequestTimeout, "the request took too long to arrive")
			return
		}
		_ = rc.SetReadDeadline(time.Time{})
		r.Body = io.NopCloser(bytes.NewReader(body))
	}
	ctx := context.WithValue(r.Context(), keyLogin{}, nil) // nobody yet: the key is asked again
	set := map[string]mcp.Set{identity.OpensForge: mcp.Forge, identity.OpensOrgLook: mcp.OrgLook, identity.OpensOrg: mcp.Org, identity.OpensOrgEdit: mcp.OrgEdit, identity.OpensSettings: mcp.Settings}[key.opens]
	mcp.Serve(w, r, set, func(method, path string, body []byte) (int, []byte) {
		ask, err := http.NewRequestWithContext(ctx, method, path, bytes.NewReader(body))
		if err != nil {
			return http.StatusBadRequest, nil
		}
		ask.Host, ask.RemoteAddr = r.Host, r.RemoteAddr
		ask.Header.Set("Authorization", r.Header.Get("Authorization"))
		out := &kept{unread: unread{header: http.Header{}, status: http.StatusOK}}
		s.inner.ServeHTTP(&answer{ResponseWriter: out}, ask)
		return out.status, out.body.Bytes()
	})
}
