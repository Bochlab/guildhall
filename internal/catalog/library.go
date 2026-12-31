package catalog

import (
	"context"
	"regexp"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/ludus"
)

// Ludus can put repository addresses in both names and receipts. Only display identifiers.
var libraryID = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.+-]*$`)

func receipt(v string) string {
	if libraryID.MatchString(v) {
		return v
	}
	return ""
}

// Library fails a partial read so the browser can retain the last complete snapshot.
func (c *Catalog) Library(ctx context.Context) (api.RangeLibrary, error) {
	var out api.RangeLibrary
	ts, err := c.ludus.Templates(ctx)
	if err != nil {
		return out, err
	}
	building, err := c.ludus.BuildingTemplates(ctx)
	if err != nil {
		return out, err
	}
	global, personal, err := c.ludus.Ansible(ctx)
	if err != nil {
		return out, err
	}
	g, err := c.load(ctx)
	if err != nil {
		return out, err
	}
	builds := map[string]string{}
	for _, t := range ts {
		builds[t.Name] = "not built"
		if t.Built {
			builds[t.Name] = "built"
		}
	}
	for _, name := range building {
		builds[name] = "building"
	}
	out.Items = []api.LibraryItem{}
	starter := map[string]bool{}
	for _, r := range c.readyMade {
		for _, d := range r.need {
			if d.Kind == "template" && d.Origin != "folder" {
				starter[d.Name] = true
			}
		}
	}
	for name, state := range builds {
		if libraryID.MatchString(name) {
			out.Items = append(out.Items, api.LibraryItem{Name: name, Kind: "template", Scope: "global", Build: state, Starter: starter[name]})
		}
	}
	add := func(scope string, items []ludus.Installed) {
		for i, item := range items {
			items[i].Version = receipt(item.Version)
			if libraryID.MatchString(item.Name) {
				out.Items = append(out.Items, api.LibraryItem{Name: item.Name, Kind: item.Kind, Scope: scope, Version: items[i].Version})
			}
		}
	}
	add("global", global)
	add("personal", personal)
	out.Dependencies = g.dependencies(builds)
	serverState{global, true}.compare(out.Dependencies)
	out.CheckedAt = c.Now()
	return out, nil
}

// Keep the more expensive Source catalogs off the build status polling path.
func (c *Catalog) LibraryOffers(ctx context.Context) (api.LibraryOffers, error) {
	out := api.LibraryOffers{Offers: []api.LibraryOffer{}}
	list, err := c.ludus.Sources(ctx, "")
	if err != nil {
		return out, err
	}
	for _, source := range list.Sources {
		cat, err := c.ludus.Sources(ctx, source.ID)
		if err != nil {
			return api.LibraryOffers{}, err
		}
		for _, a := range cat.Assets {
			kind := strings.TrimPrefix(a.Kind, "galaxy-")
			name := a.Name
			if name == "" {
				name = a.ID
			}
			if slices.Contains([]string{"template", "role", "collection"}, kind) && libraryID.MatchString(name) {
				out.Offers = append(out.Offers, api.LibraryOffer{Source: source.ID, Name: name, Kind: kind, Version: receipt(a.Version)})
			}
		}
	}
	return out, nil
}
