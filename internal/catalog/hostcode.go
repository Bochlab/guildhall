package catalog

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"regexp"
	"slices"
	"strings"

	"go.yaml.in/yaml/v3"

	"github.com/Bochlab/guildhall/internal/db"
)

// What a Range design makes the Ludus host run: Ansible, with Proxmox credentials in reach, runs every role and
// collection there, templates are built there, and most of a range config is handed to Ansible. Guildhall decides what is
// new by itself, from digests and from the config, never from what an Author says of it.

// inertKeys are the keys of a VM or the router in a range config that only size, name, connect or snapshot it. Any
// other key, known or not, may make Ludus fetch or run something. Keys of Ludus 2.3.11's range-config schema.
var inertKeys = map[string]bool{"vm_name": true, "hostname": true, "template": true, "vlan": true, "ip_last_octet": true, "force_ip": true,
	"ram_gb": true, "ram_min_gb": true, "cpus": true, "full_clone": true, "domain": true, "testing": true, "roles": true}

// plainVars are the only template expressions that count as text: Ansible evaluates any other on the Ludus host.
var plainVars = regexp.MustCompile(`\{\{ *(range_id|range_second_octet) *\}\}`)

// pinned is a version that names one release: a branch, "latest" or a range of versions does not.
var pinned = regexp.MustCompile(`^v?\d+(\.\d+)*([.+-][0-9A-Za-z.+-]+)?$`)

// hostKeys lists the parts of a range config that make the Ludus host fetch or run something, each with its value.
func hostKeys(config string) ([]string, error) {
	var doc map[string]any
	dec := yaml.NewDecoder(strings.NewReader(config))
	if err := dec.Decode(&doc); err != nil {
		return nil, fmt.Errorf("the range config: %w", err)
	} else if !errors.Is(dec.Decode(new(any)), io.EOF) { // Guildhall and Ansible must read the same thing
		return nil, errors.New("the range config holds more than one YAML document")
	}
	var out []string
	add := func(where, key string, v any) {
		b, err := json.Marshal(v)
		if err != nil { // a map with keys that are no text
			b = fmt.Appendf(nil, "%v", v)
		}
		out = append(out, where+" "+key+": "+string(b))
	}
	machine := func(where string, v any) error {
		m, ok := v.(map[string]any)
		if !ok {
			return errors.New("the range config: " + where + " is not a set of keys")
		}
		for _, k := range slices.Sorted(maps.Keys(m)) {
			v := m[k]
			if w, ok := v.(map[string]any); ok && k == "windows" && len(w) == 1 {
				if on, ok := w["sysprep"].(bool); ok {
					v = on
				}
			}
			_, flag := v.(bool)
			if inertKeys[k] && !evaluated(v) || flag && (k == "windows" || k == "linux" || k == "macos") {
				continue
			}
			add(where, k, v)
		}
		return nil
	}
	for _, k := range slices.Sorted(maps.Keys(doc)) {
		v := doc[k]
		switch {
		case k == "ludus":
			vms, _ := v.([]any)
			for i, vm := range vms {
				where := fmt.Sprintf("VM %d", i+1)
				if m, ok := vm.(map[string]any); ok && m["vm_name"] != nil {
					where = fmt.Sprintf("VM %v", m["vm_name"])
				}
				if err := machine(where, vm); err != nil {
					return nil, err
				}
			}
		case k == "router" && v != nil:
			if err := machine("the router", v); err != nil {
				return nil, err
			}
		case k == "network" && !evaluated(v), v == nil:
		default:
			add("the range config's", k, v)
		}
	}
	return out, nil
}

// evaluated reports whether v holds a template expression that Ansible would run.
func evaluated(v any) bool {
	switch v := v.(type) {
	case string:
		v = plainVars.ReplaceAllString(v, "")
		return strings.Contains(v, "{{") || strings.Contains(v, "{%") || strings.Contains(v, "{#")
	case []any:
		return slices.ContainsFunc(v, evaluated)
	case map[string]any:
		for k, x := range v {
			if evaluated(k) || evaluated(x) {
				return true
			}
		}
	case map[any]any:
		return true
	}
	return false
}

// newCode says what Range design release b would newly run on the Ludus host: every role, collection and template that
// is not exactly one a published release uses and Ludus holds now, and what of its range config the project's last
// published release did not have.
func (g graph) newCode(b db.Blueprint, last *db.Blueprint) ([]string, error) {
	published := map[int64]bool{}
	for _, o := range g.blueprints {
		if o.ApprovedAt.Valid {
			for _, id := range g.links[o.ID] {
				published[id] = true
			}
		}
	}
	out := []string{}
	for _, d := range g.deps {
		if !slices.Contains(g.links[b.ID], d.ID) || managed(d) || ludusCopy(d) {
			continue
		}
		switch {
		case d.Origin == "galaxy" && !pinned.MatchString(d.Version):
			out = append(out, fmt.Sprintf("the %s %s at %q, which can be other code each time", d.Kind, d.Name, d.Version))
		case published[d.ID] && (d.InstalledAt.Valid || g.historical(d)): // history: its Ranges run the approved copy there now
		case d.Origin == "galaxy" && d.Kind == "role": // Galaxy serves a role from its Git repository
			out = append(out, fmt.Sprintf("the role %s %s from Ansible Galaxy, a Git tag its owner can move to other code", d.Name, d.Version))
		default:
			out = append(out, fmt.Sprintf("the %s %s %s", d.Kind, d.Name, d.Version))
		}
	}
	keys, err := hostKeys(b.RangeConfig)
	if err != nil {
		return nil, err
	}
	var had []string
	if last != nil {
		if had, err = hostKeys(last.RangeConfig); err != nil {
			return nil, err
		}
	}
	for _, k := range keys {
		if !slices.Contains(had, k) {
			out = append(out, "in the range config, "+clip(k, maxDiag))
		}
	}
	return out, nil
}
