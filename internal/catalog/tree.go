package catalog

import (
	"bytes"
	"cmp"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"image/png"
	"io/fs"
	"math"
	"path"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing/fstest"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/api"
)

// Ludus's router when a range config sets none (server-config.yml and
// range-management/ludus.yml at 2.3.11).
const (
	routerTemplate = "debian-13-x64-server-template"
	routerRAMGB    = 2
	routerCPUs     = 2
)

type dep struct {
	Kind, Name, Version, Origin, Digest string
	dir                                 string // a folder role's directory
}

type depKey struct{ kind, name string }

func (d dep) key() depKey { return depKey{d.Kind, d.Name} }

type blueprint struct {
	Slug, Digest, Version, Name, Description string
	Tags                                     []string
	RangeConfig, Requirements                string
	Workstation                              *api.Workstation
	Banner                                   []byte // its own banner.png; nil when it has none
	deps                                     []depKey
	config                                   string // the range config's file name
}

type tree struct {
	blueprints []blueprint
	deps       []dep        // each Dependency once, in the order first seen
	files      fstest.MapFS // what was parsed, of a project
	// templateErrs says why a folder template, by name, cannot be installed; badTemplates why a
	// folder in templates/ could not be read at all, so its template has no name.
	templateErrs map[string]error
	badTemplates []string
}

type vmConfig struct {
	VMName      string  `yaml:"vm_name"`
	Hostname    string  `yaml:"hostname"`
	Template    string  `yaml:"template"`
	VLAN        int     `yaml:"vlan"`
	IPLastOctet int     `yaml:"ip_last_octet"`
	RAMGB       float64 `yaml:"ram_gb"`
	CPUs        int     `yaml:"cpus"`
	Roles       []any   `yaml:"roles"` // a name, or a map with a name and depends_on
	Windows     any     `yaml:"windows"`
	Domain      struct {
		FQDN string `yaml:"fqdn"`
		Role string `yaml:"role"`
	} `yaml:"domain"`
}

// controls is the domain a VM is a domain controller of, or empty.
func (v vmConfig) controls() string {
	if v.Domain.Role == "primary-dc" || v.Domain.Role == "alt-dc" {
		return strings.ToLower(v.Domain.FQDN)
	}
	return ""
}

// isWindows reports whether a VM is a Windows one: it has windows: settings, or a template named win..., as Ludus's own are.
// shortcut: a custom Windows template without windows: is graded over SSH and its state Checks fail. Read the template's
// OS from Ludus if that bites.
func (v vmConfig) isWindows() bool { return v.Windows != nil || strings.HasPrefix(v.Template, "win") }

// The parts of a range config Guildhall reads. Ludus's own schema is
// docs/static/schemas/range-config.json at 2.3.11.
type rangeConfig struct {
	Ludus  []vmConfig `yaml:"ludus"`
	Router *struct {
		VMName   string  `yaml:"vm_name"`
		Hostname string  `yaml:"hostname"`
		Template string  `yaml:"template"`
		RAMGB    float64 `yaml:"ram_gb"`
		CPUs     int     `yaml:"cpus"`
		Roles    []any   `yaml:"roles"`
	} `yaml:"router"`
	Network struct {
		InterVLANDefault string   `yaml:"inter_vlan_default"`
		ExternalDefault  string   `yaml:"external_default"`
		WireGuardDefault string   `yaml:"wireguard_vlan_default"`
		Blocked          []string `yaml:"always_blocked_networks"`
		Rules            []struct {
			Name     string `yaml:"name"`
			VLANSrc  any    `yaml:"vlan_src"`
			HostSrc  any    `yaml:"ip_last_octet_src"`
			VLANDst  any    `yaml:"vlan_dst"`
			HostDst  any    `yaml:"ip_last_octet_dst"`
			Protocol string `yaml:"protocol"`
			Ports    any    `yaml:"ports"`
			Action   string `yaml:"action"`
		} `yaml:"rules"`
	} `yaml:"network"`
}

// router is the range's router VM with Ludus's defaults filled in.
func (rc rangeConfig) router() api.VM {
	vm := api.VM{Name: "router", Hostname: "router", Template: routerTemplate, RAMGB: routerRAMGB, CPUs: routerCPUs, Router: true}
	if r := rc.Router; r != nil {
		vm.Name = cmp.Or(r.VMName, vm.Name)
		vm.Hostname = cmp.Or(r.Hostname, vm.Hostname)
		vm.Template = cmp.Or(r.Template, vm.Template)
		vm.RAMGB = cmp.Or(r.RAMGB, vm.RAMGB)
		vm.CPUs = cmp.Or(r.CPUs, vm.CPUs)
	}
	return vm
}

var (
	rangeIDVar = regexp.MustCompile(`\{\{\s*range_id\s*\}\}`)
	hostName   = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.-]{0,62}$`)
)

// inRange is a name in a range config as Ludus fills it in: Guildhall names its Ranges r and five characters.
func inRange(name string) string { return rangeIDVar.ReplaceAllString(name, "r00000") }

// maxNetBIOS is how much of a Windows VM's hostname Windows keeps.
const maxNetBIOS = 15

func netBIOS(hostname string) string {
	h := inRange(hostname)
	return h[:min(len(h), maxNetBIOS)]
}

// fits refuses what Ludus 2.3.11 would refuse only at the launch: a value its range-config.json does not take, and names
// and addresses that its ludus-api/yaml_validate.go finds twice.
func (rc rangeConfig) fits() error {
	names, hosts, addresses, domains := map[string]bool{}, map[string]bool{}, map[[2]int]string{}, map[[2]string]string{}
	for i, v := range rc.Ludus {
		field, vm := fmt.Sprintf("ludus/%d/", i), cmp.Or(v.VMName, strconv.Itoa(i+1))
		host, address := [2]string{strings.ToLower(v.Domain.FQDN), strings.ToLower(netBIOS(v.Hostname))}, [2]int{v.VLAN, v.IPLastOctet}
		switch {
		case v.Template == commandoTemplate && v.Windows == nil:
			return on(field+"system", "VM %s uses Commando. Set System to Windows so Ludus connects with WinRM instead of waiting for SSH.", vm)
		case !hostName.MatchString(inRange(v.VMName)):
			return on(field+"vm_name", "VM %s: its name takes letters, digits, '.' and '-', starts with a letter or digit, and has at most 63 of them with the Range's ID", vm)
		case names[v.VMName]:
			return on(field+"vm_name", "VM %s: another VM has this name", vm)
		case !hostName.MatchString(inRange(v.Hostname)):
			return on(field+"hostname", "VM %s: its hostname takes letters, digits, '.' and '-', starts with a letter or digit, and has at most 63 of them with the Range's ID", vm)
		case hosts[v.Hostname]:
			return on(field+"hostname", "VM %s: another VM has this hostname", vm)
		case v.Domain.FQDN != "" && domains[host] != "":
			return on(field+"hostname", "VM %s: Windows keeps %d characters of a hostname, and with the Range's ID, which takes 6, they are the same as those of VM %s in this domain: shorten one", vm, maxNetBIOS, domains[host])
		case v.VLAN < 2 || v.VLAN > 255:
			return on(field+"vlan", "VM %s: its VLAN is a whole number from 2 to 255", vm)
		case v.IPLastOctet < 1 || v.IPLastOctet > 253:
			return on(field+"ip_last_octet", "VM %s: the last number of its address (ip_last_octet) is a whole number from 1 to 253", vm)
		case addresses[address] != "":
			return on(field+"ip_last_octet", "VM %s: VM %s has this address in the same VLAN", vm, addresses[address])
		case v.RAMGB < 1 || v.RAMGB > 4096 || v.RAMGB != math.Trunc(v.RAMGB):
			return on(field+"ram_gb", "VM %s: its memory (ram_gb) is a whole number of GB from 1 to 4096", vm)
		case v.CPUs < 1 || v.CPUs > 512:
			return on(field+"cpus", "VM %s: its CPUs are a whole number from 1 to 512", vm)
		}
		names[v.VMName], hosts[v.Hostname], addresses[address], domains[host] = true, true, vm, vm
	}
	return nil
}

// notes says what Ludus takes but does not do as written: a Windows hostname that Windows shortens, and a rule or a role
// that names a network or a VM which is not there, and would mean another one that later gets the name.
func notes(config string) (out []string) {
	var rc rangeConfig
	if yaml.Unmarshal([]byte(config), &rc) != nil {
		return nil
	}
	for _, v := range rc.Ludus {
		if n := len(inRange(v.Hostname)); v.isWindows() && n > maxNetBIOS {
			out = append(out, fmt.Sprintf("VM %s: its hostname has %d characters with the Range's ID, which takes 6, and Windows keeps the first %d.", v.VMName, n, maxNetBIOS))
		}
		for _, ref := range v.Roles {
			m, _ := ref.(map[string]any)
			on, _ := m["depends_on"].([]any)
			for _, x := range on {
				d, _ := x.(map[string]any)
				i := slices.IndexFunc(rc.Ludus, func(o vmConfig) bool { return inRange(o.VMName) == inRange(fmt.Sprint(d["vm_name"])) })
				if i < 0 || !slices.ContainsFunc(rc.Ludus[i].Roles, func(r any) bool { return roleName(r) == fmt.Sprint(d["role"]) }) {
					out = append(out, fmt.Sprintf("VM %s: its role %s waits for the role %v on the VM %v, which is not there.", v.VMName, roleName(ref), d["role"], d["vm_name"]))
				}
			}
		}
	}
	for _, r := range rc.Network.Rules {
		for _, vlan := range []any{r.VLANSrc, r.VLANDst} {
			if n, ok := vlan.(int); ok && !slices.ContainsFunc(rc.Ludus, func(v vmConfig) bool { return v.VLAN == n }) {
				out = append(out, fmt.Sprintf("The rule %q names VLAN %d, which no VM is in.", r.Name, n))
			}
		}
	}
	return out
}

type requirements struct {
	Roles       []struct{ Name, Version string } `yaml:"roles"`
	Collections []struct{ Name, Version string } `yaml:"collections"`
}

// parseTree reads a Ludus source tree, a project's layout: blueprints/<id>/ and ansible/roles/<name>/.
// shortcut: no ansible/collections/ yet, and blueprints sit one level deep; read them when content ships some.
func parseTree(fsys fs.FS) (tree, error) {
	s := tree{templateErrs: map[string]error{}}
	index := map[depKey]bool{}
	add := func(d dep) depKey {
		if !index[d.key()] {
			index[d.key()] = true
			s.deps = append(s.deps, d)
		}
		return d.key()
	}

	localRoles := map[string]string{} // a role's directory and its full name, each to the name Ludus installs
	roleDirs, err := fs.ReadDir(fsys, "ansible/roles")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	for _, e := range roleDirs {
		if !e.IsDir() {
			continue
		}
		dir := path.Join("ansible/roles", e.Name())
		if !folderName.MatchString(e.Name()) {
			// Ludus shell-quotes the uploaded file's name into the role's name (InstallRoleFromTar at 2.3.11).
			return s, fmt.Errorf("%s: a role folder's name may hold only letters, digits, '.', '_', and '-'", dir)
		}
		name, digest, err := seedRole(fsys, dir)
		if err != nil {
			return s, fmt.Errorf("%s: %w", dir, err)
		}
		localRoles[e.Name()], localRoles[name] = name, name
		// The content digest is the version: a changed role is a new one.
		add(dep{Kind: "role", Name: name, Version: digest[:12], Origin: "folder", Digest: digest, dir: dir})
	}

	// A Blueprint naming one of these uses it, not a template of the Ludus server's.
	tplDirs, err := fs.ReadDir(fsys, "templates")
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return s, err
	}
	for _, e := range tplDirs {
		if !e.IsDir() {
			continue
		}
		name, sum, err := seedTemplate(fsys, path.Join("templates", e.Name()))
		switch {
		case name == "":
			s.badTemplates = append(s.badTemplates, err.Error())
			continue
		case err != nil:
			s.templateErrs[name] = err
		}
		add(dep{Kind: "template", Name: name, Version: sum[:12], Origin: "folder", Digest: sum, dir: path.Join("templates", e.Name())})
	}

	bpDirs, err := fs.ReadDir(fsys, "blueprints")
	if err != nil {
		return s, err
	}
	for _, e := range bpDirs {
		if !e.IsDir() {
			continue
		}
		dir := path.Join("blueprints", e.Name())
		b, err := seedBlueprint(fsys, dir, localRoles, add)
		if err != nil {
			return s, fmt.Errorf("%s: %w", dir, err)
		}
		// A changed role makes a new version of every Blueprint that uses it.
		parts := [][]byte{[]byte(b.Digest)}
		for _, d := range s.deps {
			if d.Digest != "" && slices.Contains(b.deps, d.key()) {
				parts = append(parts, []byte(d.Digest))
			}
		}
		b.Digest = digest(parts...)
		s.blueprints = append(s.blueprints, b)
	}
	return s, nil
}

func seedBlueprint(fsys fs.FS, dir string, localRoles map[string]string, add func(dep) depKey) (blueprint, error) {
	var b blueprint
	manifest, err := fs.ReadFile(fsys, path.Join(dir, "blueprint.yml"))
	if err != nil {
		return b, err
	}
	var m struct {
		ID, Name, Description, Version, Config string
		Tags                                   []string
	}
	if err := yaml.Unmarshal(manifest, &m); err != nil {
		return b, inFile("blueprint.yml", "", err)
	}
	for _, x := range [][3]string{{"id", m.ID, "the folder's name"}, {"name", m.Name, "what people see"}, {"version", m.Version, "such as 0.1.0"}, {"config", m.Config, "the range config's file, such as range-config.yml"}} {
		if x[1] == "" {
			return b, inFile("blueprint.yml", x[0], fmt.Errorf("blueprint.yml needs %s, %s", x[0], x[2]))
		}
	}
	cfg := path.Join(dir, m.Config)
	if !strings.HasPrefix(cfg, dir+"/") {
		return b, fmt.Errorf("blueprint.yml: config %q is outside the Range design's folder", m.Config)
	}
	config, err := fs.ReadFile(fsys, cfg)
	if errors.Is(err, fs.ErrNotExist) {
		return b, inFile("blueprint.yml", "config", fmt.Errorf("blueprint.yml: config names %s, which is missing: write that file beside blueprint.yml", m.Config))
	} else if err != nil {
		return b, err
	}
	reqs, err := optional(fsys, path.Join(dir, "requirements.yml"))
	if err != nil {
		return b, err
	}
	ext, err := optional(fsys, path.Join(dir, "guildhall.yml"))
	if err != nil {
		return b, err
	}
	banner, err := readBanner(fsys, path.Join(dir, "banner.png"))
	if err != nil {
		return b, err
	}
	var x struct{ Workstation *api.Workstation }
	if err := yaml.Unmarshal(ext, &x); err != nil {
		return b, inFile("guildhall.yml", "", fmt.Errorf("guildhall.yml: %w", err))
	}
	var rc rangeConfig
	if err := yaml.Unmarshal(config, &rc); err != nil {
		return b, inFile(m.Config, "", fmt.Errorf("%s: %w", m.Config, err))
	}
	if err := rc.fits(); err != nil {
		return b, inFile(m.Config, fieldOf(err), err)
	}
	var r requirements
	if err := yaml.Unmarshal(reqs, &r); err != nil {
		return b, inFile("requirements.yml", "", fmt.Errorf("requirements.yml: %w", err))
	}

	b = blueprint{
		Slug: m.ID, Version: m.Version, Name: m.Name, Description: strings.TrimSpace(m.Description), Tags: m.Tags,
		config: m.Config, RangeConfig: string(config), Requirements: string(reqs), Workstation: x.Workstation, Banner: banner,
		Digest: digest(manifest, config, reqs, ext),
	}
	if banner != nil { // only then, so a Blueprint with no banner keeps the digest it always had
		b.Digest = digest([]byte(b.Digest), banner)
	}
	if b.Tags == nil {
		b.Tags = []string{}
	}
	need := func(k depKey) {
		if !slices.Contains(b.deps, k) {
			b.deps = append(b.deps, k)
		}
	}

	galaxy := map[string]string{}
	for _, role := range r.Roles {
		if role.Version == "" {
			return b, inFile("requirements.yml", "roles", fmt.Errorf("requirements.yml: the role %q needs a pinned version, such as version: 1.2.3", role.Name))
		}
		galaxy[role.Name] = role.Version
	}
	collections := map[string]bool{}
	for _, c := range r.Collections {
		if c.Version == "" {
			return b, inFile("requirements.yml", "collections", fmt.Errorf("requirements.yml: the collection %q needs a pinned version, such as version: 1.2.3", c.Name))
		}
		collections[c.Name] = true
	}
	// inCollection reports whether name is a role of a pinned collection, as namespace.collection.role.
	inCollection := func(name string) bool {
		p := strings.Split(name, ".")
		return len(p) == 3 && p[2] != "" && collections[p[0]+"."+p[1]]
	}
	useRoles := func(vm string, roles []any) error {
		for _, ref := range roles {
			name := roleName(ref)
			switch v, ok := galaxy[name]; {
			case name == GraderRole:
				return fmt.Errorf("VM %s uses the role %s, which is Guildhall's own: Guildhall adds it to a Range Unit's VMs itself", vm, name)
			case localRoles[name] == name:
				need(depKey{"role", name})
			case localRoles[name] != "":
				// Ludus refuses a deploy that names the role any other way (seen live on 2.3.11).
				return fmt.Errorf("VM %s uses the role %q, which Ludus installs as %q (from galaxy_info in its meta/main.yml): use that name", vm, name, localRoles[name])
			case ok:
				need(add(dep{Kind: "role", Name: name, Version: v, Origin: "galaxy"}))
			case inCollection(name): // it comes with the collection, which the Range design needs anyway
			default:
				return fmt.Errorf("VM %s uses the role %q, which is neither in ansible/roles nor in requirements.yml: put its folder in ansible/roles, copied unchanged if it is approved here, or pin its version in requirements.yml if it comes from Ansible Galaxy", vm, name)
			}
		}
		return nil
	}
	vmNames := []string{}
	for i, vm := range rc.Ludus {
		vmNames = append(vmNames, vm.VMName)
		need(add(dep{Kind: "template", Name: vm.Template, Origin: "ludus"}))
		if err := useRoles(vm.VMName, vm.Roles); err != nil {
			return b, inFile(m.Config, fmt.Sprintf("ludus/%d/roles", i), err)
		}
	}
	if rc.Router != nil {
		if err := useRoles("router", rc.Router.Roles); err != nil {
			return b, inFile(m.Config, "router/roles", err)
		}
	}
	need(add(dep{Kind: "template", Name: rc.router().Template, Origin: "ludus"}))
	for _, c := range r.Collections {
		need(add(dep{Kind: "collection", Name: c.Name, Version: c.Version, Origin: "galaxy"}))
	}

	if w := b.Workstation; w != nil {
		if !slices.Contains(vmNames, w.VM) {
			return b, inFile("guildhall.yml", "workstation/vm", fmt.Errorf("guildhall.yml: the Workstation VM %q is not in %s, whose VMs are %s", w.VM, m.Config, strings.Join(vmNames, ", ")))
		}
		if !slices.Contains(w.Allowed, w.Default) {
			return b, inFile("guildhall.yml", "workstation/default", fmt.Errorf("guildhall.yml: the default Workstation %q is not in allowed: add it there, or make one of those the default", w.Default))
		}
		for _, t := range w.Allowed {
			need(add(dep{Kind: "template", Name: t, Origin: "ludus"}))
		}
	}
	return b, nil
}

// seedRole returns a role's name as Ludus installs it, and a digest of
// all its files. Ludus names it <namespace or author>.<role_name or dir> from
// meta/main.yml when both are galaxy tokens, else the directory
// (roleGalaxyName in ansible_inventory.go at 2.3.11).
func seedRole(fsys fs.FS, dir string) (string, string, error) {
	name := path.Base(dir)
	if b, err := fs.ReadFile(fsys, path.Join(dir, "meta/main.yml")); err == nil {
		var meta struct {
			GalaxyInfo struct {
				RoleName  string `yaml:"role_name"`
				Namespace string `yaml:"namespace"`
				Author    string `yaml:"author"`
			} `yaml:"galaxy_info"`
		}
		if yaml.Unmarshal(b, &meta) == nil {
			g := meta.GalaxyInfo
			ns := cmp.Or(strings.TrimSpace(g.Namespace), strings.TrimSpace(g.Author))
			role := cmp.Or(strings.TrimSpace(g.RoleName), name)
			if galaxyToken.MatchString(ns) && galaxyToken.MatchString(role) {
				name = ns + "." + role
			}
		}
	}
	var parts [][]byte
	err := fs.WalkDir(fsys, dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		b, err := fs.ReadFile(fsys, p)
		parts = append(parts, []byte(p), b)
		return err
	})
	return name, digest(parts...), err
}

var galaxyToken = regexp.MustCompile(`^[A-Za-z0-9_-]+$`)

// RAMGB is the RAM a Range of this range config uses: the sum of ram_gb across
// its VMs. Ludus 2.3.11 requires ram_gb on every VM but the router, which
// defaults to 2 GB (range-config.jsonschema and range-management/ludus.yml).
func RAMGB(rangeConfig string) (float64, error) {
	b := api.Blueprint{RangeConfig: rangeConfig}
	err := describe(&b)
	return b.RAMGB, err
}

// Network returns the VMs, router first, and the network a range config describes, marking ws's VM.
func Network(rangeConfig string, ws *api.Workstation) ([]api.VM, api.Network, error) {
	b := api.Blueprint{RangeConfig: rangeConfig, Workstation: ws}
	err := describe(&b)
	return b.VMs, b.Network, err
}

// describe fills in what a stored Blueprint's card and drawer show from its range config.
func describe(b *api.Blueprint) error {
	var rc rangeConfig
	if err := yaml.Unmarshal([]byte(b.RangeConfig), &rc); err != nil {
		return err
	}
	b.VMs = []api.VM{rc.router()}
	for _, v := range rc.Ludus {
		b.VMs = append(b.VMs, api.VM{
			Name: v.VMName, Hostname: v.Hostname, Template: v.Template, VLAN: v.VLAN, IPLastOctet: v.IPLastOctet,
			RAMGB: v.RAMGB, CPUs: v.CPUs, Workstation: b.Workstation != nil && b.Workstation.VM == v.VMName,
			Windows: v.isWindows(), Domain: v.Domain.FQDN, DomainRole: v.Domain.Role, Controls: v.controls(),
		})
	}
	for _, v := range b.VMs {
		b.RAMGB += v.RAMGB
		b.CPUs += v.CPUs
	}
	n := rc.Network // what Ludus does where nothing is said: its schema at 2.3.11
	b.Network = api.Network{
		InterVLANDefault: cmp.Or(n.InterVLANDefault, "ACCEPT"), ExternalDefault: cmp.Or(n.ExternalDefault, "ACCEPT"),
		WireGuardDefault: cmp.Or(n.WireGuardDefault, "REJECT"), Blocked: append([]string{}, n.Blocked...), Rules: []api.NetworkRule{},
	}
	host := func(v any) string {
		if v == nil {
			return ""
		}
		return fmt.Sprint(v)
	}
	for _, r := range n.Rules {
		b.Network.Rules = append(b.Network.Rules, api.NetworkRule{
			Name: r.Name, VLANSrc: fmt.Sprint(r.VLANSrc), VLANDst: fmt.Sprint(r.VLANDst), HostSrc: host(r.HostSrc), HostDst: host(r.HostDst),
			Protocol: r.Protocol, Ports: fmt.Sprint(r.Ports), Action: r.Action,
		})
	}
	return nil
}

func roleName(ref any) string {
	if m, ok := ref.(map[string]any); ok {
		return fmt.Sprint(m["name"])
	}
	return fmt.Sprint(ref)
}

func optional(fsys fs.FS, name string) ([]byte, error) {
	b, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return b, err
}

// digest hashes parts with their lengths, so moving bytes between parts changes it.
func digest(parts ...[]byte) string {
	h := sha256.New()
	for _, p := range parts {
		fmt.Fprintf(h, "%d:", len(p))
		h.Write(p)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// The largest banner.png taken: the art skill makes 384x128, and anything near this limit is not a banner.
const (
	maxBannerBytes = 256 << 10
	maxBannerSide  = 1536
)

// readBanner reads a Blueprint's own banner.png, which must be a PNG no bigger than a banner needs; nil when there is none.
func readBanner(fsys fs.FS, name string) ([]byte, error) {
	b, err := fs.ReadFile(fsys, name)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	cfg, err := png.DecodeConfig(bytes.NewReader(b))
	switch {
	case err != nil:
		return nil, errors.New("banner.png is not a PNG")
	case len(b) > maxBannerBytes || cfg.Width > maxBannerSide || cfg.Height > maxBannerSide:
		return nil, fmt.Errorf("banner.png is %dx%d and %d KB; a banner is at most %dx%d and %d KB (384x128 is the size it shows at)",
			cfg.Width, cfg.Height, len(b)>>10, maxBannerSide, maxBannerSide, maxBannerBytes>>10)
	}
	return b, nil
}
