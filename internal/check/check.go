// Package check is guildhall check: it sends a folder of content to Guildhall as drafts, with the person's API key, and
// prints what Guildhall finds in each project.
package check

import (
	"archive/tar"
	"cmp"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
)

// Exit codes.
const (
	ExitClean    = 0 // every project can be released
	ExitProblems = 1
	ExitUsage    = 2
	ExitFailed   = 3 // Guildhall could not be reached, or refused
	ExitFirst    = 4 // nothing is wrong but that a Range design is to be published first
)

const usage = `guildhall check [--json] [--latest] [--insecure-http] [folder] saves the Courses and Range designs in folder (the current
one when left out) as drafts in Guildhall, and prints what it finds wrong with each. Nothing is released by it.

It remembers, in your cache folder, which revision of each project this folder is at. When someone saved a newer one, on
the page or from another folder, it stops and names them. --latest saves on top of the newest all the same, as in CI.

It reads GUILDHALL_URL, the address of Guildhall, and the API key you made on your Profile page: from GUILDHALL_API_KEY, or from
the file GUILDHALL_API_KEY_FILE names. --json prints a list of the projects, each with its problems. The key goes out over
https only, or to this machine; --insecure-http also sends it over plain http, where everyone on the network can read it.

Exit codes: 0 nothing is wrong, 1 something is, 2 a wrong command, 3 Guildhall could not be reached or refused,
4 nothing is wrong so far, but a Course launches a Range design that is not published yet: publish it, then check again.
`

// Main runs "guildhall check" with args, the words after "check", and returns its exit code.
func Main(ctx context.Context, args []string, getenv func(string) string, stdout, stderr io.Writer) int {
	at, err := url.Parse(getenv("GUILDHALL_URL"))
	key := getenv("GUILDHALL_API_KEY")
	if f := getenv("GUILDHALL_API_KEY_FILE"); key == "" && f != "" {
		b, err := os.ReadFile(f)
		if err != nil {
			fmt.Fprintln(stderr, "guildhall check:", err)
			return ExitUsage
		}
		key = strings.TrimSpace(string(b))
	}
	flags := map[string]bool{"--json": false, "--latest": false, "--insecure-http": false}
	for len(args) > 0 {
		if _, ok := flags[args[0]]; !ok {
			break
		}
		flags[args[0]], args = true, args[1:]
	}
	if len(args) > 1 || len(args) == 1 && strings.HasPrefix(args[0], "-") || err != nil || at.Host == "" || key == "" {
		fmt.Fprint(stderr, usage)
		return ExitUsage
	}
	if ip := net.ParseIP(at.Hostname()); at.Scheme != "https" && !(at.Scheme == "http" && (flags["--insecure-http"] || at.Hostname() == "localhost" || ip.IsLoopback())) {
		fmt.Fprintln(stderr, "guildhall check: GUILDHALL_URL is not https, so anyone on the network could read your API key. Use https, or --insecure-http on a network you trust.")
		return ExitUsage
	}
	dir := "."
	if len(args) == 1 {
		dir = args[0]
	}
	c := client{at: strings.TrimRight(at.String(), "/"), key: key}
	c.seen = seenFile(getenv, c.at, dir)
	found, err := c.run(ctx, dir, flags["--latest"])
	if err == nil && flags["--json"] {
		err = json.NewEncoder(stdout).Encode(found)
	} else if err == nil {
		text(stdout, found)
	}
	if err != nil {
		fmt.Fprintln(stderr, "guildhall check:", err)
		return ExitFailed
	}
	var first []string
	for _, r := range found {
		for _, x := range r.Problems {
			if x.Needs == "" {
				return ExitProblems
			}
			first = append(first, x.Needs)
		}
	}
	if len(first) == 0 {
		return ExitClean
	}
	slices.Sort(first)
	fmt.Fprintf(stderr, "guildhall check: publish %s first, in the Forge, then check again: the rest of a Range Unit is read once its Range design is published.\n", strings.Join(slices.Compact(first), ", "))
	return ExitFirst
}

// Result is one project of the folder, as it was saved, with what Check finds in it.
type Result struct {
	api.Imported
	URL      string        `json:"url"`
	Problems []api.Problem `json:"problems"`
	Warnings []string      `json:"warnings"` // what stops nothing, such as a key that a release had and this has not
}

type client struct{ at, key, seen string }

// seenFile is where the revisions that a folder is at on one Guildhall are kept; empty without a cache folder.
func seenFile(getenv func(string) string, at, dir string) string {
	cache := getenv("XDG_CACHE_HOME")
	if home := getenv("HOME"); cache == "" && home != "" {
		cache = filepath.Join(home, ".cache")
	}
	full, err := filepath.Abs(dir)
	if cache == "" || err != nil {
		return ""
	}
	return filepath.Join(cache, "guildhall", fmt.Sprintf("%x.json", sha256.Sum256([]byte(at+"\n"+full))))
}

func (c client) upload(ctx context.Context, dir string, base map[string]int32) (saved []api.Imported, err error) {
	pr, pw := io.Pipe()
	go func() { pw.CloseWithError(pack(pw, dir)) }()
	defer pr.Close()
	q := url.Values{}
	for _, project := range slices.Sorted(maps.Keys(base)) {
		q.Add("base", fmt.Sprintf("%s@%d", project, base[project]))
	}
	return saved, c.call(ctx, "POST", "/api/forge/archives?"+q.Encode(), pr, &saved)
}

func (c client) run(ctx context.Context, dir string, latest bool) ([]Result, error) {
	base := map[string]int32{}
	if b, err := os.ReadFile(c.seen); err == nil {
		json.Unmarshal(b, &base)
	}
	saved, err := c.upload(ctx, dir, base)
	if no := new(refusal); errors.As(err, &no) && no.Answer.Code == "moved" {
		if !latest {
			return nil, fmt.Errorf("%w. guildhall check --latest saves on top of them", err)
		}
		for _, m := range no.Answer.Moved {
			base[m.Project] = m.Revision
		}
		saved, err = c.upload(ctx, dir, base)
	}
	if err != nil {
		return nil, err
	}
	for _, s := range saved {
		folder := "blueprints/"
		if s.Kind == "course" {
			folder = "courses/"
		}
		base[folder+s.Slug] = s.Revision
	}
	if b, err := json.Marshal(base); err == nil && c.seen != "" { // without it, the next check asks once more than it must
		_ = errors.Join(os.MkdirAll(filepath.Dir(c.seen), 0o700), os.WriteFile(c.seen, b, 0o600))
	}
	out := []Result{}
	for _, s := range saved {
		var p api.ProjectDetail
		if err := c.call(ctx, "GET", fmt.Sprintf("/api/forge/projects/%d", s.ProjectID), nil, &p); err != nil {
			return nil, err
		}
		out = append(out, Result{s, fmt.Sprintf("%s/forge/projects/%d", c.at, s.ProjectID), p.Problems, p.Warnings})
	}
	return out, nil
}

func text(w io.Writer, found []Result) {
	for _, r := range found {
		state := "nothing changed"
		if r.New {
			state = "saved"
		}
		fmt.Fprintf(w, "%s %s: %s, revision %d, %s\n", r.Kind, r.Slug, state, r.Revision, r.URL)
		for _, x := range r.Problems {
			where := x.Path
			if x.Line > 0 {
				where += fmt.Sprintf(":%d", x.Line)
			}
			fmt.Fprintf(w, "  %s\n", strings.TrimPrefix(where+": "+x.Message, ": "))
		}
		for _, x := range r.Warnings {
			fmt.Fprintf(w, "  good to know: %s\n", x)
		}
	}
}

// pack writes the content folders of dir as a gzipped tar. A link is an error, as Guildhall takes none.
func pack(w io.Writer, dir string) error {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return err
	}
	defer root.Close()
	zw := gzip.NewWriter(w)
	tw := tar.NewWriter(zw)
	for _, top := range []string{"courses", "blueprints", "ansible", "templates"} {
		err := fs.WalkDir(root.FS(), top, func(p string, d fs.DirEntry, err error) error {
			if errors.Is(err, fs.ErrNotExist) && p == top {
				return nil
			} else if err != nil || d.IsDir() {
				return err
			}
			if !d.Type().IsRegular() {
				return fmt.Errorf("%s is not a file: Guildhall takes no links", p)
			}
			b, err := root.ReadFile(filepath.FromSlash(p))
			if err != nil {
				return err
			}
			if err := tw.WriteHeader(&tar.Header{Name: p, Mode: 0o644, Size: int64(len(b))}); err != nil {
				return err
			}
			_, err = tw.Write(b)
			return err
		})
		if err != nil {
			return err
		}
	}
	return errors.Join(tw.Close(), zw.Close())
}

// web follows no redirect, so the key goes to the address given and nowhere else.
var web = &http.Client{Timeout: 5 * time.Minute, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}

// refusal is what Guildhall answered instead.
type refusal struct {
	Answer api.Error
	status int
}

func (e *refusal) Error() string {
	return fmt.Sprintf("Guildhall answered %d: %s", e.status, e.Answer.Error)
}

func (c client) call(ctx context.Context, method, path string, body io.Reader, out any) error {
	r, err := http.NewRequestWithContext(ctx, method, c.at+path, body)
	if err != nil {
		return err
	}
	r.Header.Set("Authorization", "Bearer "+c.key)
	res, err := web.Do(r)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	if res.StatusCode/100 != 2 {
		no := &refusal{status: res.StatusCode}
		json.NewDecoder(io.LimitReader(res.Body, 1<<20)).Decode(&no.Answer)
		no.Answer.Error = cmp.Or(no.Answer.Error, "is GUILDHALL_URL its address?")
		return no
	}
	return json.NewDecoder(res.Body).Decode(out)
}
