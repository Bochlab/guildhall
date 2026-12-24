package live_test

import (
	"cmp"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io/fs"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/ludus"
	"github.com/Bochlab/guildhall/internal/ludus/fakeludus"
)

// liveTemplates are what the live tests deploy. Every router is a Debian 13 too.
var liveTemplates = []string{"debian-13-x64-server-template", "kali-x64-desktop-template", "win2022-server-x64-template"}

// TestLiveEnvironment checks a real Ludus before a live test starts a Range, and only reads. It has an opt-in of its own, as
// GUILDHALL_LIVE lets the tests beside it change that server. docs/dev/testing.md has the setup:
//
//	GUILDHALL_LIVE_CHECK=1 scripts/test.sh go ./internal/live -v -run '^TestLiveEnvironment$'
func TestLiveEnvironment(t *testing.T) {
	if os.Getenv("GUILDHALL_LIVE_CHECK") != "1" {
		t.Skip("live environment check: set GUILDHALL_LIVE_CHECK=1, LUDUS_URL, LUDUS_API_KEY, and LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE")
	}
	version, err := checkEnvironment(t.Context(), os.Getenv)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("ready: the certificate is the trusted one, Ludus is %s, the key is an admin's, and built are %s", version, strings.Join(liveTemplates, ", "))
}

var release = regexp.MustCompile(`^v?\d+\.\d+\.\d+`)

// checkEnvironment returns the release of the Ludus that getenv describes, once the live tests can run on it. Unlike them it
// trusts no certificate on sight. Its errors never carry the address, the key or anything the server answered.
func checkEnvironment(ctx context.Context, getenv func(string) string) (string, error) {
	cfg := ludus.Config{URL: getenv("LUDUS_URL"), APIKey: getenv("LUDUS_API_KEY"),
		CAFile: getenv("LUDUS_CA_FILE"), Fingerprint: getenv("LUDUS_TLS_FINGERPRINT")}
	var missing []string
	if cfg.URL == "" {
		missing = append(missing, "LUDUS_URL")
	}
	if cfg.APIKey == "" {
		missing = append(missing, "LUDUS_API_KEY")
	}
	if cfg.CAFile == "" && cfg.Fingerprint == "" {
		missing = append(missing, "LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE")
	}
	switch {
	case len(missing) > 0:
		return "", fmt.Errorf("not set: %s", strings.Join(missing, ", "))
	case strings.ContainsAny(cfg.APIKey, " \t\r\n"):
		return "", errors.New("LUDUS_API_KEY must be one line without spaces")
	}
	lc, err := ludus.New(ctx, cfg, nil, nil)
	var file *fs.PathError
	if errors.As(err, &file) {
		return "", fmt.Errorf("LUDUS_CA_FILE cannot be read: %w", file.Err)
	} else if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, time.Minute)
	defer cancel()

	version, err := lc.Version(ctx)
	if err != nil {
		return "", explain("its version", err)
	}
	version = release.FindString(version) // no more than this of the answer is shown
	if version == "" {
		return "", errors.New("Ludus did not name a version such as " + ludus.MinVersion)
	} else if ludus.Older(version) {
		return "", fmt.Errorf("Ludus is %s, and the live tests need %s or newer", version, ludus.MinVersion)
	}
	user, err := lc.Self(ctx)
	if err != nil {
		return "", explain("whose key this is", err)
	} else if !user.IsAdmin {
		return "", errors.New("LUDUS_API_KEY is not an admin's: use the key of the admin user made for the live tests")
	}
	have, err := lc.Templates(ctx)
	if err != nil {
		return "", explain("its templates", err)
	}
	var lacking []string
	for _, name := range liveTemplates {
		if i := slices.IndexFunc(have, func(x ludus.Template) bool { return x.Name == name }); i < 0 {
			lacking = append(lacking, name+" (missing)")
		} else if !have[i].Built {
			lacking = append(lacking, name+" (not built)")
		}
	}
	if len(lacking) > 0 {
		return "", errors.New("Ludus lacks templates the live tests deploy: " + strings.Join(lacking, ", "))
	}
	return version, nil
}

// explain says why Ludus did not tell what was asked, in words of its own.
func explain(asked string, err error) error {
	var refused *ludus.StatusError
	switch {
	case errors.Is(err, ludus.ErrCertWrong):
		return errors.New("the certificate does not match LUDUS_TLS_FINGERPRINT, so the key was not sent")
	case errors.As(err, new(*tls.CertificateVerificationError)):
		return errors.New("the certificate does not pass LUDUS_CA_FILE (another CA, another name, or expired), so the key was not sent")
	case errors.As(err, &refused) && (refused.Status == http.StatusUnauthorized || refused.Status == http.StatusForbidden):
		return fmt.Errorf("Ludus refused LUDUS_API_KEY with %d when asked for %s: it is wrong, replaced, or the ROOT key", refused.Status, asked)
	case errors.As(err, &refused):
		return fmt.Errorf("Ludus answered %d when asked for %s: see its log", refused.Status, asked)
	case errors.As(err, new(*url.Error)):
		return fmt.Errorf("no answer over HTTPS from LUDUS_URL when asked for %s: check the address, the port, DNS and the firewall", asked)
	}
	return fmt.Errorf("the answer for %s is not one of the Ludus API: check LUDUS_URL", asked)
}

func TestTheEnvironmentCheck(t *testing.T) {
	elsewhere := fakeludus.New(t)
	const leak = "leaked-by-the-server"
	for name, c := range map[string]struct {
		env   map[string]string // over a right one
		ca    bool              // trust by LUDUS_CA_FILE
		setup func(*fakeludus.Server)
		want  string // in the error; empty when it passes
		calls int    // that reach the server
	}{
		"fingerprint":         {calls: 3},
		"CA file":             {ca: true, calls: 3},
		"nothing set":         {env: map[string]string{"LUDUS_URL": "", "LUDUS_API_KEY": "", "LUDUS_TLS_FINGERPRINT": ""}, want: "not set: LUDUS_URL, LUDUS_API_KEY, LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE"},
		"no trust":            {env: map[string]string{"LUDUS_TLS_FINGERPRINT": ""}, want: "not set: LUDUS_TLS_FINGERPRINT or LUDUS_CA_FILE"},
		"both trusts":         {env: map[string]string{"LUDUS_CA_FILE": "/ca.pem"}, want: "not both"},
		"no CA file there":    {env: map[string]string{"LUDUS_TLS_FINGERPRINT": "", "LUDUS_CA_FILE": "/nowhere/" + leak}, want: "LUDUS_CA_FILE cannot be read"},
		"bad fingerprint":     {env: map[string]string{"LUDUS_TLS_FINGERPRINT": leak}, want: "64 hex digits"},
		"plain http":          {env: map[string]string{"LUDUS_URL": "http://" + leak}, want: "https://"},
		"key of two lines":    {env: map[string]string{"LUDUS_API_KEY": leak + "\n"}, want: "one line"},
		"another fingerprint": {env: map[string]string{"LUDUS_TLS_FINGERPRINT": elsewhere.Fingerprint()}, want: "does not match LUDUS_TLS_FINGERPRINT"},
		"another CA":          {ca: true, setup: func(s *fakeludus.Server) { s.RotateCertificate(t) }, want: "does not pass LUDUS_CA_FILE"},
		"server gone":         {setup: (*fakeludus.Server).Stop, want: "no answer over HTTPS"},
		"wrong key":           {env: map[string]string{"LUDUS_API_KEY": leak}, want: "refused LUDUS_API_KEY with 401", calls: 1},
		"ROOT key":            {env: map[string]string{"LUDUS_API_KEY": fakeludus.RootKey}, want: "refused LUDUS_API_KEY with 403", calls: 1},
		"not an admin":        {setup: func(s *fakeludus.Server) { s.SetAdmin(false) }, want: "not an admin's", calls: 2},
		"server error":        {setup: func(s *fakeludus.Server) { s.FailOnce("GET", "/api/v2/templates", "") }, want: "answered 500 when asked for its templates", calls: 3},
		"redirect":            {setup: func(s *fakeludus.Server) { s.RedirectTo(elsewhere.URL) }, want: "answered 307", calls: 1},
		"old version":         {setup: func(s *fakeludus.Server) { s.SetVersion("2.3.10+" + leak) }, want: "Ludus is 2.3.10, and", calls: 1},
		"no version":          {setup: func(s *fakeludus.Server) { s.SetVersion(leak) }, want: "did not name a version", calls: 1},
		"templates": {setup: func(s *fakeludus.Server) {
			s.RemoveTemplate("kali-x64-desktop-template")
			s.FailBuild("win2022-server-x64-template")
		}, want: "deploy: kali-x64-desktop-template (missing), win2022-server-x64-template (not built)", calls: 3},
	} {
		t.Run(name, func(t *testing.T) {
			s := fakeludus.New(t)
			for _, x := range liveTemplates {
				s.FinishBuild(x)
			}
			env := map[string]string{"LUDUS_URL": s.URL, "LUDUS_API_KEY": fakeludus.Key, "LUDUS_TLS_FINGERPRINT": s.Fingerprint()}
			if c.ca {
				env["LUDUS_TLS_FINGERPRINT"], env["LUDUS_CA_FILE"] = "", filepath.Join(t.TempDir(), "ca.pem")
				if err := os.WriteFile(env["LUDUS_CA_FILE"], s.CertificatePEM(), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			for k, v := range c.env {
				env[k] = v
			}
			if c.setup != nil {
				c.setup(s)
			}
			version, err := checkEnvironment(t.Context(), func(k string) string { return env[k] })
			said := fmt.Sprint(version, err)
			if c.want == "" && (err != nil || version != "2.3.11") || c.want != "" && (err == nil || !strings.Contains(said, c.want)) {
				t.Errorf("got %q, want %q", said, cmp.Or(c.want, "2.3.11"))
			}
			for _, secret := range []string{leak, fakeludus.Key, fakeludus.RootKey, s.URL, "Invalid API key", "ROOT key can only", "fake: "} {
				if strings.Contains(said, secret) {
					t.Errorf("%q shows %q", said, secret)
				}
			}
			calls := s.Calls()
			if len(calls) != c.calls {
				t.Errorf("%d calls reached the server, want %d: %+v", len(calls), c.calls, calls)
			}
			for _, x := range calls {
				if x.Method != "GET" || !slices.Contains([]string{"/api/v2/", "/api/v2/user", "/api/v2/templates"}, x.Path) || len(x.Query) > 0 {
					t.Errorf("the check called %s %s", x.Method, x.Path)
				}
			}
		})
	}
	if calls := elsewhere.Calls(); len(calls) > 0 {
		t.Errorf("another server was called: %+v", calls)
	}
}

// A template a live test starts to deploy has to be in the check as well.
func TestTheEnvironmentCheckKnowsTheTemplates(t *testing.T) {
	files, _ := filepath.Glob("*_live_test.go")
	files = append(files, "../../starter/blueprints/kali-desktop/range-config.yml")
	var used []string
	for _, f := range files {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		for _, m := range regexp.MustCompile(`(?m)^\s+template: (\S+)`).FindAllSubmatch(b, -1) {
			used = append(used, string(m[1]))
		}
	}
	slices.Sort(used)
	if used = slices.Compact(used); !slices.Equal(used, liveTemplates) {
		t.Errorf("the live tests deploy %v, and the check looks for %v", used, liveTemplates)
	}
}
