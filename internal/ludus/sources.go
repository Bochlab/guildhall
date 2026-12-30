package ludus

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"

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
	if strings.ContainsAny(s, ":?#") || sourceText(s) != s {
		return "External dependency"
	}
	return s
}

// A catalog can repeat a Git address in its display metadata. Omit the
// whole field rather than trying to separate credentials from a URL.
func sourceText(s string) string {
	if strings.ContainsAny(s, "/@\\\r\n") {
		return ""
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
			if !sourceID.MatchString(s.SourceID) {
				continue
			}
			if _, err := time.Parse(time.RFC3339, s.LastSyncedAt); err != nil {
				s.LastSyncedAt = ""
			}
			out.Sources = append(out.Sources, api.LudusSource{
				ID: s.SourceID, Name: sourceText(s.Name), Type: sourceText(s.Type),
				Description: sourceText(s.Description), License: sourceText(s.License),
				LastSyncedAt: s.LastSyncedAt, LastSyncStatus: sourceText(s.LastSyncStatus),
			})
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
			out.Assets = append(out.Assets, api.LudusAsset{
				Galaxy: strings.HasPrefix(kind, "galaxy-") && (v.Type == "" || v.Type == "galaxy") && name != "" && assetName(name) == name,
				Kind:   kind, ID: sourceText(v.ID), Name: assetName(name), Description: sourceText(v.Description),
				Version: sourceText(v.Version), InstalledVersion: sourceText(v.InstalledVersion),
				State: sourceText(v.State), Requires: needs,
			})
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
