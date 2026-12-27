package catalog

import (
	"archive/zip"
	"bytes"
	"context"
	"database/sql"
	"encoding/xml"
	"errors"
	"net/url"
	"slices"
	"strconv"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/db"
)

// LaunchedUnit is the Range Unit another LMS launches: the release its package names, whatever was published since.
type LaunchedUnit struct {
	ID      string // of its AU in the package
	Course  db.Course
	Unit    api.CourseUnit
	AU      int
	Exam    bool
	Retired bool // only who started the Course goes on
	Newer   bool // but another release of it can be started
}

// LaunchedUnit finds unit of the published release that key names (course_packages.activity_key).
func (c *Catalog) LaunchedUnit(ctx context.Context, key, unit string) (LaunchedUnit, error) {
	var out LaunchedUnit
	q := db.Or(ctx, c.pool)
	co, err := q.CourseByKey(ctx, key)
	if errors.Is(err, sql.ErrNoRows) || err == nil && co.Status == "candidate" {
		return out, ErrNoCourse
	} else if err != nil {
		return out, err
	}
	p, err := c.playable(ctx, q, co.ID)
	if err != nil {
		return out, err
	}
	us, err := units(co)
	if err != nil {
		return out, err
	}
	i := slices.IndexFunc(us, func(u api.CourseUnit) bool { return u.Kind == KindRange && u.Key == unit })
	au := slices.IndexFunc(p.m.AUs, func(a PackageAU) bool { return a.Kind == KindRange && a.Key == unit })
	if i < 0 || au < 0 {
		return out, ErrNoCourse
	}
	face, err := q.FaceCourse(ctx, co.Slug)
	if err != nil {
		return out, err
	}
	out = LaunchedUnit{ID: exportedAU(co.Slug, unit, key), Course: co, Unit: us[i], AU: au, Exam: co.Style == "exam", Retired: face.Status != "approved" || co.Status == "retired", Newer: face.Status == "approved"}
	out.Unit.Title = cmpOr(out.Unit.Title, out.Unit.Key)
	return out, nil
}

// exportedAU is the ID of unit's AU in the package of the release that key names. An LMS repeats it in each launch, which
// shows what it launched, whatever address was opened.
func exportedAU(slug, unit, key string) string {
	return publisherBase + url.PathEscape(slug) + "/au/" + url.PathEscape(unit) + "/" + key
}

// Export is published Course release id as a cmi5 package for another LMS: only its Range Units, each an address at
// base (GUILDHALL_URL) that names this release. It holds their titles and summaries, and nothing they are graded by.
func (c *Catalog) Export(ctx context.Context, id int64, base string) (co db.Course, pkg []byte, err error) {
	co, us, key, err := exported(ctx, db.Or(ctx, c.pool), id)
	if err != nil {
		return co, nil, err
	}
	var cs xmlCourseStructure
	cs.Course.ID = publisherBase + url.PathEscape(co.Slug)
	cs.Course.Title, cs.Course.Description = lang(co.Title), lang(cmpOr(co.Description, co.Title))
	for _, u := range us {
		moveOn, mastery := MoveOnPassed, strconv.FormatFloat(u.PassMark, 'f', -1, 64)
		if u.MoveOn == MoveOnNotApplicable {
			moveOn, mastery = MoveOnNotApplicable, ""
		}
		cs.AUs = append(cs.AUs, xmlAU{ID: exportedAU(co.Slug, u.Key, key), MoveOn: moveOn, MasteryScore: mastery,
			// Guildhall lets no other site frame it.
			LaunchMethod: "OwnWindow", Title: lang(cmpOr(u.Title, u.Key)), Description: lang(cmpOr(u.Summary, cmpOr(u.Title, u.Key))),
			URL: base + "/launch/" + key + "/" + url.PathEscape(u.Key)})
	}
	b, err := xml.MarshalIndent(cs, "", "  ")
	if err != nil {
		return co, nil, err
	}
	var buf bytes.Buffer
	z := zip.NewWriter(&buf)
	w, err := z.Create("cmi5.xml")
	if err == nil {
		_, err = w.Write(append([]byte(xml.Header), b...))
	}
	err = errors.Join(err, z.Close())
	return co, buf.Bytes(), err
}

// exports says whether Course release id has a package for another LMS.
func exports(ctx context.Context, q *db.Queries, id int64) (bool, error) {
	var no *RefusedError
	_, _, _, err := exported(ctx, q, id)
	if errors.As(err, &no) {
		return false, nil
	}
	return err == nil, err
}

// exported is what the package of Course release id for another LMS holds, its Range Units, and the key it is launched
// by; or a RefusedError that says why it has none.
func exported(ctx context.Context, q *db.Queries, id int64) (co db.Course, us []api.CourseUnit, key string, err error) {
	if co, err = q.GetCourse(ctx, id); err != nil {
		return co, nil, "", db.NoRow(err, ErrNoCourse)
	}
	row, err := q.GetCoursePackage(ctx, id)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return co, nil, "", err
	}
	if us, err = units(co); err != nil {
		return co, nil, "", err
	}
	us = slices.DeleteFunc(us, func(u api.CourseUnit) bool { return u.Kind != KindRange })
	switch {
	case co.Style == "exam":
		err = refused("An Exam cannot be launched from another LMS, so it has no package for one.")
	case co.Status != "approved":
		err = refused("Only a published release has a package for another LMS.")
	case len(us) == 0 || row.ActivityKey == "":
		err = refused("This Course has no Range Unit, and only those can be launched from another LMS.")
	}
	return co, us, row.ActivityKey, err
}
