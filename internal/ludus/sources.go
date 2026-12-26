package ludus

import (
	"context"
	"errors"
	"regexp"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
)

// SourceIDRegex in Ludus 2.3.11, dto/requests.go. A source ID is one path component.
var sourceID = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)
var ErrSourceID = errors.New("invalid Ludus source ID")

// SourceCatalogDTO in dto/responses.go. Some collection names are Git URLs.
// Leave addresses and any embedded access tokens out of the browser response.
type sourceItem struct {
	ID, Name, Description, Version, InstalledVersion, State, Type, Fqcn       string
	RequiredTemplates, RequiredLocalRoles, RequiredRoles, RequiredCollections []string
}

func assetName(s string) string {
	if strings.ContainsAny(s, "/:@?#\\") {
		return "External dependency"
	}
	return s
}

func (c *Client) Sources(ctx context.Context, id string) (api.LudusSources, error) {
	out := api.LudusSources{Sources: []api.LudusSource{}, Assets: []api.LudusAsset{}}
	if id == "" {
		var list []struct{ SourceID, Name, Type, Description, License, LastSyncedAt, LastSyncStatus string }
		if err := c.get(ctx, "/sources", &list); err != nil {
			return out, err
		}
		for _, s := range list {
			out.Sources = append(out.Sources, api.LudusSource{ID: s.SourceID, Name: s.Name, Type: s.Type, Description: s.Description, License: s.License, LastSyncedAt: s.LastSyncedAt, LastSyncStatus: s.LastSyncStatus})
		}
		return out, nil
	}
	if !sourceID.MatchString(id) {
		return out, ErrSourceID
	}
	var cat struct {
		SourceID                                string
		Blueprints                              struct{ Items, RequiredRoles, RequiredCollections []sourceItem }
		Templates, LocalRoles, LocalCollections []sourceItem
	}
	if err := c.get(ctx, "/sources/"+id+"/catalog", &cat); err != nil {
		return out, err
	}
	if cat.SourceID != id {
		return out, errors.New("Ludus returned a different source")
	}
	out.SourceID = id
	add := func(kind string, items []sourceItem) {
		for _, v := range items {
			name := v.Name
			if v.Type == "git" {
				name = v.Fqcn
				if name == "" {
					name = "Git collection"
				}
			}
			needs := []string{}
			for _, names := range [][]string{v.RequiredTemplates, v.RequiredLocalRoles, v.RequiredRoles, v.RequiredCollections} {
				for _, n := range names {
					needs = append(needs, assetName(n))
				}
			}
			out.Assets = append(out.Assets, api.LudusAsset{Kind: kind, ID: v.ID, Name: assetName(name), Description: v.Description, Version: v.Version, InstalledVersion: v.InstalledVersion, State: v.State, Requires: needs})
		}
	}
	add("blueprint", cat.Blueprints.Items)
	add("template", cat.Templates)
	add("role", cat.LocalRoles)
	add("collection", cat.LocalCollections)
	add("galaxy-role", cat.Blueprints.RequiredRoles)
	add("galaxy-collection", cat.Blueprints.RequiredCollections)
	return out, nil
}
