package org

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// maxLevels is far more than anybody tells apart.
const maxLevels = 12

// ErrLevelUsed means a proficiency level to remove has a Work Role, whose records would lose what they say.
var ErrLevelUsed = errors.New("a Work Role has this level, also an archived one: rename the level instead")

// levels are the proficiency levels of every Organization, the lowest of each first.
type levels []db.ProficiencyLevel

func (o *Orgs) levels(ctx context.Context, q *db.Queries) (levels, error) {
	return q.ListLevels(ctx)
}

// of names the level of a Work Role, empty for one without.
func (l levels) of(w db.WorkRole) string {
	if i := slices.IndexFunc(l, func(x db.ProficiencyLevel) bool { return w.LevelID.Valid && x.ID == w.LevelID.Int64 }); i >= 0 {
		return l[i].Name
	}
	return ""
}

// title names a Work Role with its level.
func (l levels) title(w db.WorkRole) string { return titled(w.Name, l.of(w)) }

func titled(name, level string) string {
	if level == "" {
		return name
	}
	return name + ", " + level
}

// in are the levels of a team, which are those of the last in path: the Organization it is in.
func (l levels) in(path []db.Organization) []api.RoleName {
	out := []api.RoleName{}
	for _, x := range l {
		if len(path) > 0 && x.OrganizationID == path[len(path)-1].ID {
			out = append(out, api.RoleName{ID: x.ID, Name: x.Name})
		}
	}
	return out
}

// SetLevels gives an Organization its proficiency levels, the lowest first. A Work Role keeps its level when that is renamed
// or moved, and a level that one has stays.
func (o *Orgs) SetLevels(ctx context.Context, who Asker, organization int64, req api.LevelsRequest) error {
	return o.act(ctx, who, func(ctx context.Context, q *db.Queries, r Reach) error {
		if !r.Runs(organization) {
			return ErrNotFound
		}
		og, err := q.GetOrganization(ctx, organization)
		if err != nil {
			return db.NoRow(err, ErrNotFound)
		}
		if og.ParentID.Valid {
			return &TextError{"A team has the levels of its Organization."}
		}
		return setLevels(ctx, q, organization, req.Levels)
	})
}

func setLevels(ctx context.Context, q *db.Queries, organization int64, want []api.RoleName) error {
	if len(want) > maxLevels {
		return &TextError{fmt.Sprintf("At most %d levels.", maxLevels)}
	}
	all, err := q.ListLevels(ctx)
	if err != nil {
		return err
	}
	roles, err := q.ListWorkRoles(ctx, 0)
	if err != nil {
		return err
	}
	names := map[string]bool{}
	for i, x := range want {
		if want[i].Name, err = text("The name of a level", x.Name, 40, true); err != nil {
			return err
		}
		key := strings.ToLower(want[i].Name)
		if names[key] {
			return &TextError{"Two levels have the same name."}
		}
		names[key] = true
	}
	var had []int64
	for _, x := range all {
		if x.OrganizationID != organization {
			continue
		}
		had = append(had, x.ID)
		if !slices.ContainsFunc(want, func(w api.RoleName) bool { return w.ID == x.ID }) {
			if slices.ContainsFunc(roles, func(w db.WorkRole) bool { return w.LevelID.Valid && w.LevelID.Int64 == x.ID }) {
				return ErrLevelUsed
			}
			if err := q.RemoveLevel(ctx, x.ID); err != nil {
				return err
			}
			continue
		}
		// Out of the way first: two levels may swap their names.
		if err := q.ChangeLevel(ctx, db.ChangeLevelParams{ID: x.ID, Name: x.Name, Key: fmt.Sprintf("\n%d", x.ID), Place: x.Place}); err != nil {
			return err
		}
	}
	seen := map[int64]bool{}
	for i, x := range want {
		key := strings.ToLower(x.Name)
		if x.ID == 0 {
			_, err = q.AddLevel(ctx, db.AddLevelParams{OrganizationID: organization, Name: x.Name, Key: key, Place: int64(i)})
		} else if !slices.Contains(had, x.ID) || seen[x.ID] { // another's, or gone since the page was read
			return ErrChanged
		} else {
			err = q.ChangeLevel(ctx, db.ChangeLevelParams{ID: x.ID, Name: x.Name, Key: key, Place: int64(i)})
		}
		if err != nil {
			return err
		}
		seen[x.ID] = true
	}
	return nil
}
