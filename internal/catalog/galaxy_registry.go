package catalog

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"testing/fstest"
	"time"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/source"
)

const registry = "https://galaxy.ansible.com"

var (
	galaxyName     = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]*\.[a-zA-Z0-9_][a-zA-Z0-9_-]*$`)
	galaxyVersion  = regexp.MustCompile(`^v?[0-9]+(\.[0-9]+){1,3}(-[0-9A-Za-z]+([.-][0-9A-Za-z]+)*)?$`)
	githubPart     = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_.-]*$`)
	ErrGalaxyInput = errors.New("Choose a role or collection, enter namespace.name and pin an exact release such as 1.2.3.")
	ErrRegistry    = errors.New("Could not verify this release. Check its name and version on Ansible Galaxy and try again.")
)

func galaxyGet(ctx context.Context, address string) ([]byte, error) {
	// Only two fixed HTTPS origins. Never follow a tag or a registry redirect to an arbitrary host.
	client := http.Client{Timeout: 30 * time.Second, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		if len(via) > 3 || r.URL.Scheme != "https" || r.URL.Host != via[0].URL.Host || r.URL.User != nil {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, address, nil)
	if err != nil {
		return nil, ErrRegistry
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, ErrRegistry
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return nil, ErrRegistry
	}
	limit := int64(2 << 20)
	if req.URL.Host == "codeload.github.com" {
		limit = maxDesign
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, limit+1))
	if err != nil || int64(len(b)) > limit {
		return nil, ErrRegistry
	}
	return b, nil
}

type galaxyPackage struct {
	review api.GalaxyReview
	role   []byte
}

func (c *Catalog) inspect(ctx context.Context, r api.GalaxyRequest) (galaxyPackage, error) {
	p := galaxyPackage{review: api.GalaxyReview{Dependencies: []string{}, Designs: []string{}}}
	ns, name, _ := strings.Cut(r.Name, ".")
	if (r.Kind != "role" && r.Kind != "collection") || len(r.Name) > 128 || len(r.Version) > 64 || !galaxyName.MatchString(r.Name) || !galaxyVersion.MatchString(r.Version) ||
		(r.Kind == "collection" && (strings.Contains(r.Name, "-") || strings.HasPrefix(r.Version, "v") || strings.ToLower(r.Name) != r.Name)) {
		return p, ErrGalaxyInput
	}
	if r.Kind == "collection" {
		b, err := c.GalaxyGet(ctx, registry+"/api/v3/collections/"+ns+"/"+name+"/versions/"+r.Version+"/")
		var m struct {
			Namespace, Collection struct{ Name string }
			Version               string
			Artifact              struct{ SHA256 string }
			Metadata              struct{ Dependencies map[string]string }
		}
		if err != nil || json.Unmarshal(b, &m) != nil || m.Namespace.Name != ns || m.Collection.Name != name || m.Version != r.Version || m.Metadata.Dependencies == nil {
			return p, ErrRegistry
		}
		if sum, err := hex.DecodeString(m.Artifact.SHA256); err != nil || len(sum) != sha256.Size {
			return p, ErrRegistry
		}
		p.review.Digest = m.Artifact.SHA256
		p.review.Origin = registry + "/ui/repo/published/" + ns + "/" + name + "/?version=" + r.Version
		for dep := range m.Metadata.Dependencies {
			if !galaxyName.MatchString(dep) {
				return p, ErrRegistry
			}
			p.review.Dependencies = append(p.review.Dependencies, dep)
		}
		slices.Sort(p.review.Dependencies)
	} else {
		b, err := c.GalaxyGet(ctx, registry+"/api/v1/roles/?owner__username="+ns+"&name="+name)
		var m struct {
			Results []struct {
				Name  string
				Owner string `json:"github_user"`
				Repo  string `json:"github_repo"`
			}
		}
		if err != nil || json.Unmarshal(b, &m) != nil || len(m.Results) != 1 {
			return p, ErrRegistry
		}
		repo := m.Results[0]
		if repo.Name != name || !githubPart.MatchString(repo.Owner) || !githubPart.MatchString(repo.Repo) {
			return p, ErrRegistry
		}
		project := repo.Owner + "/" + repo.Repo
		p.review.Origin = "https://github.com/" + project + "/tree/" + r.Version
		raw, err := c.GalaxyGet(ctx, "https://codeload.github.com/"+project+"/tar.gz/refs/tags/"+r.Version)
		if err != nil {
			return p, ErrRegistry
		}
		if err = p.packRole(raw, r); err != nil {
			return p, err
		}
	}
	if len(p.review.Dependencies) > 0 {
		p.review.Blocked = "This release would fetch additional code. Choose a release without dependencies. Ludus cannot pin those downloads separately."
	}
	return p, nil
}

// Galaxy role tags can move. Prepare the actual upload once per read, with a version receipt
// for Ludus, and compare the exact deterministic tar at confirmation. No host fetch of a tag.
func (p *galaxyPackage) packRole(raw []byte, r api.GalaxyRequest) error {
	files, left, err := source.Archive(raw)
	if err != nil || len(left) > 0 || files["meta/main.yml"] == nil {
		return ErrRegistry
	}
	var meta struct {
		Dependencies []any `yaml:"dependencies"`
	}
	if yaml.Unmarshal(files["meta/main.yml"], &meta) != nil {
		return ErrRegistry
	}
	for _, d := range meta.Dependencies {
		name, _ := d.(string)
		if fields, ok := d.(map[string]any); ok {
			name, _ = fields["role"].(string)
		}
		if !galaxyName.MatchString(name) {
			name = "Additional role"
		}
		p.review.Dependencies = append(p.review.Dependencies, name)
	}
	for _, f := range []string{"meta/requirements.yml", "meta/requirements.yaml"} {
		if _, ok := files[f]; ok {
			p.review.Dependencies = append(p.review.Dependencies, f)
		}
	}
	if v, ok := files["meta/version.yml"]; ok {
		var receipt struct {
			Version string `yaml:"version"`
		}
		if yaml.Unmarshal(v, &receipt) != nil || receipt.Version != r.Version {
			return ErrRegistry
		}
	} else {
		files["meta/version.yml"] = []byte(fmt.Sprintf("version: %q\n", r.Version))
	}
	tree := fstest.MapFS{}
	size := 0
	for name, data := range files {
		// Ansible searches tar members by substring to find the role root.
		if name != "meta/main.yml" && (strings.Contains(name, "meta/main.yml") || strings.Contains(name, "meta/main.yaml")) {
			return ErrRegistry
		}
		size += len(data)
		if size > maxDesign || name == "meta/.galaxy_install_info" {
			return ErrRegistry
		}
		tree["role/"+name] = &fstest.MapFile{Data: data}
	}
	p.role, err = roleTar(tree, "role", r.Name)
	if err != nil {
		return ErrRegistry
	}
	p.review.Digest = fmt.Sprintf("%x", sha256.Sum256(p.role))
	return nil
}
