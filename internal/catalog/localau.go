package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"slices"
	"sync"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
)

// LocalHome is the home page of the learner of a Preview: never a person's (ActorHome).
const LocalHome = "https://guildhall.invalid/preview"

// LocalAU is one launch of a generated AU from a package in memory, played by the same code as a Trainee's launch, with
// everything held here instead of in the database, for a staff Preview.
type LocalAU struct {
	mu *sync.Mutex
	r  *auRun
}

// LocalCourse is a package in memory and one registration in it.
type LocalCourse struct {
	Package Package
	Reg     *cmi5.Registration
	units   []api.CourseUnit
	mu      sync.Mutex
}

// NewLocalCourse is package p, with the private definitions of its units, and one learner's registration in it.
func NewLocalCourse(p Package, units []api.CourseUnit) *LocalCourse {
	return &LocalCourse{Package: p, units: units, Reg: &cmi5.Registration{Code: cmi5.UUID(), Actor: cmi5.Agent(LocalHome, "learner"),
		Course: cmi5Course(p.Manifest, "local-"+cmi5.UUID()), Records: &cmi5.Memory{}}}
}

// Launch launches AU au in mode, which ends the open one; its view serves the unit's media under files.
func (l *LocalCourse) Launch(ctx context.Context, au int, mode, returnURL, files string) (*LocalAU, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	s, err := l.Reg.Launch(ctx, au, mode, fmt.Sprintf("%s/activities/%d", returnURL, au), returnURL)
	if err != nil {
		return nil, err
	}
	r := &auRun{row: db.LaunchOfRow{AuIndex: int32(au), State: "active", Slug: l.Package.Manifest.Course}, reg: l.Reg, s: s, st: &auState{}, files: files,
		src: localSource{l.Package, l.units}}
	return &LocalAU{&l.mu, r}, r.load(ctx)
}

// localSource is a package and its definitions in memory.
type localSource struct {
	p    Package
	defs []api.CourseUnit
}

func (s localSource) pkg(context.Context) (Manifest, []byte, error) {
	return s.p.Manifest, s.p.Zip, nil
}

func (s localSource) units(context.Context) ([]api.CourseUnit, error) { return s.defs, nil }

func (s localSource) file(_ context.Context, p string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(s.p.Zip), int64(len(s.p.Zip)))
	if err != nil {
		return nil, err
	}
	for _, f := range zr.File {
		if f.Name == contentRoot+p || f.Name == importContentRoot+p {
			rc, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer rc.Close()
			return io.ReadAll(io.LimitReader(rc, maxPackageBytes))
		}
	}
	return nil, ErrNoCourseFile
}

// Session is the ID of the launch's cmi5 session.
func (l *LocalAU) Session() string { return l.r.s.ID }

// Start starts the AU as StartAU does.
func (l *LocalAU) Start(ctx context.Context) (api.AUView, error) {
	return l.do(ctx, func(r *auRun) error { return r.start(ctx) })
}

// do runs an action on the open launch and answers its view.
func (l *LocalAU) do(ctx context.Context, f func(r *auRun) error) (api.AUView, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.r.s.Open() {
		return api.AUView{}, errAUReopen
	}
	if err := f(l.r); err != nil {
		return api.AUView{}, err
	}
	return l.r.view(ctx)
}

// View is the AU as its player view shows it now.
func (l *LocalAU) View(ctx context.Context) (api.AUView, error) {
	return l.do(ctx, func(*auRun) error { return nil })
}

// Complete records a page read, as CompleteAU does.
func (l *LocalAU) Complete(ctx context.Context) (api.AUView, error) {
	return l.do(ctx, func(r *auRun) error { return r.completePage(ctx) })
}

// Save saves responses so far as a draft, as SaveAU does.
func (l *LocalAU) Save(ctx context.Context, responses map[string]string) (api.AUView, error) {
	return l.do(ctx, func(r *auRun) error { return r.saveDraft(ctx, responses) })
}

// Respond answers a knowledge check's or a quiz's questions, as RespondAU does.
func (l *LocalAU) Respond(ctx context.Context, responses map[string]string) (api.AUView, error) {
	return l.do(ctx, func(r *auRun) error { return r.answer(ctx, responses) })
}

// simulatedExt marks a Range Unit's result that no grader made: a Preview's stand-in.
const simulatedExt = "https://guildhall.invalid/cmi5/extensions/simulated-grader"

// SimulateGrade records a Range Unit's result as its grader would, passed or failed, marked simulated in the
// statement and the view: it stands in for the grader in a Preview, and proves nothing of the
// Checks, which only a test run on a real Range does. Once a result is recorded in this session, another
// needs a new launch.
func (l *LocalAU) SimulateGrade(ctx context.Context, passed bool) (api.AUView, error) {
	return l.do(ctx, func(r *auRun) error {
		if err := r.open(); err != nil {
			return err
		}
		switch {
		case r.s.Mode != cmi5.Normal:
			return errAUReview
		case r.st.Learner.Kind != KindRange:
			return &AUError{http.StatusConflict, "Only a Range Unit has a grader to simulate."}
		case r.progress().Passed:
			return errAUPassed
		case r.s.Failed:
			return errAURecorded
		}
		verb, score := cmi5.VerbFailed, 0.0
		if passed {
			verb, score = cmi5.VerbPassed, 1
			if err := r.complete(ctx); err != nil {
				return err
			}
		}
		if err := r.reg.Report(ctx, r.s, verb, map[string]any{"success": passed, "extensions": map[string]any{simulatedExt: true}}); err != nil {
			return err
		}
		return r.change(ctx, func(d *auDoc) { d.Result = &auDocResult{Score: score, Passed: passed, Simulated: true} })
	})
}

// Close ends the launch; a later action is refused.
func (l *LocalAU) Close(ctx context.Context) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.r.s.Open() {
		return nil
	}
	return l.r.reg.End(ctx)
}

// File is a media or captions file the started unit names, by its path in the Course, checked against the manifest.
func (l *LocalAU) File(ctx context.Context, p string) ([]byte, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.r
	if r.open() != nil {
		return nil, ErrNoCourseFile
	}
	if !slices.ContainsFunc(r.st.Learner.Media, func(m learnerMedia) bool { return m.File == contentRoot+p || m.Captions == contentRoot+p }) {
		return nil, ErrNoCourseFile
	}
	b, err := r.src.file(ctx, p)
	if err != nil || digestOf(b) != r.st.Files[contentRoot+p] {
		return nil, ErrNoCourseFile
	}
	return b, nil
}
