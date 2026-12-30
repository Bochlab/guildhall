package db

import (
	"context"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// accessEnds matches the statements that can take a person's access away: a role, a disable, a Class left, an Assignment, a
// Course made Private, an Exam ended, an LMS turned off. A Course retired is none: who started it goes on.
var accessEnds = regexp.MustCompile(`(?s)^(UPDATE people SET .*\b(is_admin|is_instructor|disabled) =|` +
	`DELETE FROM (ranges|classes|class_people|assignments|assignment_people|assignment_classes|campaign_courses|course_settings)\b|` +
	`UPDATE (simulations|assignments|assignment_people|assignment_classes|campaign_courses|course_settings)\b|` +
	`UPDATE lms SET name\b|INSERT INTO course_settings .*\bpublic\b|INSERT INTO exam_takes .*\bended_at =)`)

// A replacement Range cannot revive the grant for an earlier seat.
func (r LiveChallengesRow) Grant() string {
	return "simulation:" + strconv.FormatInt(r.LastRange, 10)
}

// endLostDeliveries ends each delivery, and the grants of each AU in progress, whose person no longer has any of the
// grants it was opened with. DB.Tx calls it before it commits any statement accessEnds matches. It reads the same few
// times however many are open.
//
// A grant is "staff", "public", "assignment:ID", "lms", "simulation:RANGE", or "campaign:ID:N:..." with N the person's stay in the Campaign's Class.
func (q *Queries) endLostDeliveries(ctx context.Context) error {
	live, err := q.LiveGrants(ctx)
	if err != nil || len(live) == 0 {
		return err
	}
	rows, err := q.LiveReach(ctx)
	if err != nil {
		return err
	}
	public, err := q.ListPublicCourses(ctx)
	if err != nil {
		return err
	}
	steps, err := q.ListCampaignCourses(ctx)
	if err != nil {
		return err
	}
	type key struct {
		person     int64
		assignment string
	}
	challenges, err := q.LiveChallenges(ctx, LiveChallengesParams(Who(0)))
	if err != nil {
		return err
	}
	seats := map[key]string{}
	for _, row := range challenges {
		seats[key{row.PersonID, row.Grant()}] = row.Slug
	}
	reach := map[key]LiveReachRow{}
	for _, r := range rows {
		reach[key{r.PersonID, strconv.FormatInt(r.ID, 10)}] = r
	}
	// The server's day may differ from the person's by one either way.
	yesterday, tomorrow := time.Now().UTC().AddDate(0, 0, -1).Format(time.DateOnly), time.Now().UTC().AddDate(0, 0, 1).Format(time.DateOnly)
	for _, l := range live {
		holds := func(grant string) bool {
			kind, rest, _ := strings.Cut(grant, ":")
			id, rest, _ := strings.Cut(rest, ":")
			stay, _, _ := strings.Cut(rest, ":")
			switch kind {
			case "simulation":
				slug, ok := seats[key{l.PersonID, grant}]
				return ok && slug == l.Slug
			case "staff":
				return l.IsAdmin || l.IsInstructor
			case "public":
				return slices.Contains(public, l.Slug)
			case "lms":
				return l.LmsOn
			}
			a, ok := reach[key{l.PersonID, id}]
			switch {
			case !ok || a.Ended,
				a.OpensOn.Valid && a.OpensOn.Time.Format(time.DateOnly) > tomorrow, a.ClosesOn.Valid && a.ClosesOn.Time.Format(time.DateOnly) < yesterday:
				return false
			case kind == "assignment" && a.Kind == "course":
				return a.Slug == l.Slug
			case kind == "campaign" && a.Kind == "campaign":
				return stay == strconv.FormatInt(a.Stay, 10) && l.Style == "course" &&
					slices.ContainsFunc(steps, func(s CampaignCourse) bool { return s.AssignmentID == a.ID && s.Slug == l.Slug })
			}
			return false
		}
		grants := l.Grants
		if l.DeliveryGrants != nil {
			grants = l.DeliveryGrants
		}
		if !l.Disabled && slices.ContainsFunc(grants, holds) {
			continue
		}
		if l.Delivered {
			if err := q.EndDelivery(ctx, l.ID); err != nil {
				return err
			}
		}
		if err := q.DropGrants(ctx, l.ID); err != nil {
			return err
		}
	}
	return nil
}
