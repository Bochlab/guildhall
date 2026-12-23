package server

import (
	"time"

	"github.com/Bochlab/guildhall/internal/hosting"
)

// Playback is how publishers' packages reach a browser.
type Playback struct {
	Hosting    *hosting.Hosting // the publisher site, never nil
	HandoffTTL time.Duration    // how long a publisher AU's handoff may be redeemed; 0 is catalog.HandoffTTL
}

// Option changes a Server at New.
type Option func(*Server)

// WithPlayback sets the publisher site, which the Admin page Ludus checks and publisher AUs play from.
func WithPlayback(p Playback) Option {
	return func(s *Server) {
		s.playback = p
		s.cat.UseDelivery(p.Hosting, p.HandoffTTL)
	}
}

// hostingCheck adds the Publisher hosting row to the Ludus link checklist.
func (s *Server) hostingCheck(check func(name, state, value, detail string)) {
	if why := s.playback.Hosting.Reason(); why != "" {
		check("Publisher hosting", "fail", "blocked", "Publisher packages cannot be delivered: "+why+". Built-in Courses still play.")
		return
	}
	check("Publisher hosting", "ok", "ready", "Publisher packages are delivered from "+s.playback.Hosting.Origin()+", apart from Guildhall's own pages.")
}
