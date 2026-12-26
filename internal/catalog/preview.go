package catalog

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"sync"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// A Preview is a Course project's newest revision played by the same code as a Trainee's launch (LocalAU), as one
// disposable actor in one registration. Everything of it is here, in memory: no release, Assignment, registration, Attempt, Review, XP or statement is ever stored, and a
// restart ends every Preview. Each action, under the Preview's own lock, rechecks that it is still the live one of that
// id (an ended Preview never comes back), that the same person in the same login session holds it, that it has not
// timed out, and that the project's newest revision and the published Range designs it uses are still what was built;
// anything else ends it.

var (
	// ErrNoPreview is a Preview that ended, expired, or is not this login's.
	ErrNoPreview = errors.New("this Preview has ended; take a new one from its project")
	// ErrPreviewStale ends a Preview whose project, or a Range design it uses, changed since.
	ErrPreviewStale = errors.New("the project, or a Range design it uses, changed since this Preview: take a fresh Preview")
)

// Bounds of what Preview keeps.
const (
	previewIdle     = 30 * time.Minute // a Preview no one used for this long ends
	previewLife     = 4 * time.Hour    // and any Preview this long after its snapshot
	previewCap      = 20               // Previews at once on the installation; the oldest ends first
	previewBytes    = 128 << 20        // and the most their packages take in memory, as a Course may be 60 MB
	previewLaunches = 200              // launches in one Preview
)

// Previews holds the installation's Previews.
type Previews struct {
	c   *Catalog
	now func() time.Time

	mu      sync.Mutex
	m       map[string]*preview // the live Previews by id; a Preview leaves it once, when it ends
	revoked map[int64]uint64    // by person, how often Forget ended their Previews: a Start it overtook publishes nothing
}

// preview is one Preview. The fields above mu are set before it is in Previews.m and never change.
type preview struct {
	id      string
	person  int64
	session string // SHA-256 of the login's session token
	project db.Project
	number  int32 // the revision it plays
	title   string
	pkg     Package
	units   []api.CourseUnit
	designs map[string]int64 // the published release of each Range design it uses
	course  *LocalCourse
	created time.Time
	life    context.Context    // done once the Preview ended
	end     context.CancelFunc // called with Previews.mu held, as it leaves Previews.m

	mu    sync.Mutex // one action at a time; guards the fields below
	plays []*LocalAU // by launch number - 1
	used  time.Time
}

// expired reports whether pv timed out at now. Called with pv.mu held.
func (pv *preview) expired(now time.Time) bool {
	return now.Sub(pv.used) > previewIdle || now.Sub(pv.created) > previewLife
}

// timedOut is expired for a Preview not held: one busy with an action is in use.
func (pv *preview) timedOut(now time.Time) bool {
	if !pv.mu.TryLock() {
		return false
	}
	defer pv.mu.Unlock()
	return pv.expired(now)
}

// NewPreviews keeps Previews, timed by now.
func (c *Catalog) NewPreviews(now func() time.Time) *Previews {
	return &Previews{c: c, now: now, m: map[string]*preview{}, revoked: map[int64]uint64{}}
}

// SessionKey is what a Preview keeps of a login's session token.
func SessionKey(token string) string {
	s := sha256.Sum256([]byte("guildhall preview session " + token))
	return hex.EncodeToString(s[:])
}

// designs is the live release of each Range design units launch.
func (p *Previews) designs(ctx context.Context, units []api.CourseUnit) (map[string]int64, error) {
	bs, err := db.Or(ctx, p.c.pool).ListBlueprints(ctx)
	out := map[string]int64{}
	for _, b := range bs {
		if b.Status == "approved" && slices.Contains(rangeBlueprints(units), b.Slug) {
			out[b.Slug] = b.ID
		}
	}
	return out, err
}

// Start builds Course project id's newest revision to play it. A person has at most one Preview of a Course: a new one
// ends the old, and every timed-out one ends too. allowed re-resolves the caller's login and role under the lock that
// publishes the Preview, so a role or login lost while it was built (and a role taken away and given back meanwhile)
// publishes nothing.
func (p *Previews) Start(ctx context.Context, person int64, session string, id int64, allowed func(context.Context) bool) (api.Preview, error) {
	p.mu.Lock()
	revoked := p.revoked[person]
	p.mu.Unlock()
	q := db.Or(ctx, p.c.pool)
	pr, last, err := projectOf(ctx, q, id)
	if err != nil {
		return api.Preview{}, err
	} else if pr.Kind != KindCourse {
		return api.Preview{}, refused("a Range design has no pages to preview: test it on a Range")
	}
	files, err := content(ctx, q, last.ID)
	if err != nil {
		return api.Preview{}, err
	}
	vms, err := p.c.blueprintVMs(ctx)
	if err != nil {
		return api.Preview{}, err
	}
	co, pkg, err := buildCourse(files, pr.Slug, vms)
	if err != nil {
		return api.Preview{}, err
	} else if co.imp != nil {
		return api.Preview{}, &FolderError{Reason: "courses/" + pr.Slug + ": Preview plays Courses written as course.yml; the activities of a cmi5.zip first run once it is published"}
	}
	designs, err := p.designs(ctx, co.Units)
	if err != nil {
		return api.Preview{}, err
	}
	now := p.now()
	pv := &preview{id: rand.Text(), person: person, session: session, project: pr, number: last.Number, title: co.Title, pkg: pkg, units: co.Units,
		designs: designs, course: NewLocalCourse(pkg, co.Units), created: now, used: now}
	pv.life, pv.end = context.WithCancel(context.Background())
	p.mu.Lock()
	// Forget takes p.mu after the change it acts on is stored, so a revocation is seen here or ends pv after.
	if p.revoked[person] != revoked || !allowed(ctx) {
		p.mu.Unlock()
		return api.Preview{}, ErrNoPreview
	}
	p.removeLocked(func(o *preview) bool { return o.person == person && o.project.ID == id || o.timedOut(now) })
	p.addLocked(pv)
	p.mu.Unlock()
	return pv.view(), nil
}

// addLocked keeps pv, and ends the oldest Previews until it fits with the rest. Called with p.mu held.
func (p *Previews) addLocked(pv *preview) {
	for {
		var oldest *preview
		size := len(pv.pkg.Zip)
		for _, o := range p.m {
			size += len(o.pkg.Zip)
			if oldest == nil || o.created.Before(oldest.created) {
				oldest = o
			}
		}
		if oldest == nil || len(p.m) < previewCap && size <= previewBytes {
			break
		}
		p.removeLocked(func(o *preview) bool { return o == oldest })
	}
	p.m[pv.id] = pv
}

// removeLocked ends every live Preview that match picks: it leaves the map and its actions are cancelled. Called with
// p.mu held.
func (p *Previews) removeLocked(match func(*preview) bool) {
	for id, o := range p.m {
		if match(o) {
			delete(p.m, id)
			o.end()
		}
	}
}

func (p *Previews) remove(match func(*preview) bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.removeLocked(match)
}

// Forget ends every Preview of person: their role went, or they signed out.
func (p *Previews) Forget(person int64) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.revoked[person]++
	p.removeLocked(func(o *preview) bool { return o.person == person })
}

// ForgetSession ends every Preview of a login that ended (its SessionKey).
func (p *Previews) ForgetSession(session string) {
	p.remove(func(o *preview) bool { return o.session == session })
}

// hold locks Preview id for person in session, once it is still live and has not timed out; a timed-out one ends
// here. The caller unlocks pv.mu.
func (p *Previews) hold(person int64, session, id string) (*preview, error) {
	p.mu.Lock()
	pv := p.m[id]
	p.mu.Unlock()
	if pv == nil || pv.person != person || pv.session != session {
		return nil, ErrNoPreview
	}
	pv.mu.Lock()
	if pv.life.Err() != nil { // it ended while this waited
		pv.mu.Unlock()
		return nil, ErrNoPreview
	}
	if pv.expired(p.now()) {
		p.remove(func(o *preview) bool { return o == pv })
		pv.mu.Unlock()
		return nil, ErrNoPreview
	}
	return pv, nil
}

// on runs f on Preview id, held by person in session, after the recheck: still live and in time, the project and
// the Range designs as they were. A Preview that changed ends. f's context is cancelled if the Preview ends meanwhile.
func (p *Previews) on(ctx context.Context, person int64, session, id string, f func(ctx context.Context, pv *preview) error) error {
	pv, err := p.hold(person, session, id)
	if err != nil {
		return err
	}
	defer pv.mu.Unlock()
	_, last, err := projectOf(ctx, db.Or(ctx, p.c.pool), pv.project.ID)
	var designs map[string]int64
	if err == nil {
		designs, err = p.designs(ctx, pv.units)
	}
	if errors.Is(err, ErrNoProject) || err == nil && (last.Number != pv.number || !maps.Equal(designs, pv.designs)) {
		p.remove(func(o *preview) bool { return o == pv })
		return ErrPreviewStale
	} else if err != nil {
		return err
	}
	pv.used = p.now()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	defer context.AfterFunc(pv.life, cancel)()
	if err := f(ctx, pv); err != nil {
		return err
	}
	if pv.life.Err() != nil { // it ended while f ran: what f got is no longer the Preview's
		return ErrNoPreview
	}
	return nil
}

// Get is Preview id as it stands.
func (p *Previews) Get(ctx context.Context, person int64, session, id string) (api.Preview, error) {
	var out api.Preview
	err := p.on(ctx, person, session, id, func(_ context.Context, pv *preview) error { out = pv.view(); return nil })
	return out, err
}

// Launch launches AU au of Preview id in mode (as Catalog.Launch takes it) and returns its number. It ends the
// Preview's open launch.
func (p *Previews) Launch(ctx context.Context, person int64, session, id string, au int, mode, returnURL string) (int, error) {
	n := 0
	err := p.on(ctx, person, session, id, func(ctx context.Context, pv *preview) error {
		if au < 0 || au >= len(pv.pkg.Manifest.AUs) {
			return ErrNoAU
		}
		if len(pv.plays) >= previewLaunches {
			return &AUError{409, "This Preview has opened its limit of activities. Take a fresh Preview."}
		}
		l, err := pv.course.Launch(ctx, au, mode, returnURL, fmt.Sprintf("/api/previews/%s/launches/%d/files/", url.PathEscape(pv.id), len(pv.plays)+1))
		if err != nil {
			return err
		}
		pv.plays = append(pv.plays, l)
		n = len(pv.plays)
		return nil
	})
	return n, err
}

// Play runs f on launch n of Preview id.
func (p *Previews) Play(ctx context.Context, person int64, session, id string, n int, f func(ctx context.Context, l *LocalAU) (api.AUView, error)) (api.AUView, error) {
	var out api.AUView
	err := p.on(ctx, person, session, id, func(ctx context.Context, pv *preview) error {
		if n < 1 || n > len(pv.plays) {
			return ErrNoLaunch
		}
		v, err := f(ctx, pv.plays[n-1])
		if err != nil {
			return err
		}
		v.Launch, v.Preview = int64(n), pv.id
		out = v
		return nil
	})
	return out, err
}

// File is a file of the snapshot a page of Preview id shows: an image, by its path in the Course.
func (p *Previews) File(ctx context.Context, person int64, session, id, path string) ([]byte, error) {
	var out []byte
	err := p.on(ctx, person, session, id, func(ctx context.Context, pv *preview) (err error) {
		out, err = localSource{p: pv.pkg}.file(ctx, path)
		return err
	})
	return out, err
}

// End ends Preview id.
func (p *Previews) End(ctx context.Context, person int64, session, id string) error {
	pv, err := p.hold(person, session, id)
	if err != nil {
		return err
	}
	defer pv.mu.Unlock()
	p.remove(func(o *preview) bool { return o == pv })
	return nil
}

// Live is the number of live Previews.
func (p *Previews) Live() int {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.m)
}

func (pv *preview) view() api.Preview {
	m := pv.pkg.Manifest
	out := api.Preview{ID: pv.id, ProjectID: pv.project.ID, Revision: pv.number, Title: pv.title, ExpiresAt: pv.used.Add(previewIdle)}
	if end := pv.created.Add(previewLife); end.Before(out.ExpiresAt) {
		out.ExpiresAt = end
	}
	for _, au := range m.AUs {
		a := api.PreviewActivity{Index: au.Index, Key: au.Key, Kind: au.Kind, MoveOn: au.EffectiveMoveOn}
		if i := slices.IndexFunc(pv.units, func(u api.CourseUnit) bool { return u.Key == au.Key }); i >= 0 {
			a.Title = cmpOr(pv.units[i].Title, au.Key)
		}
		out.Activities = append(out.Activities, a)
	}
	return out
}
