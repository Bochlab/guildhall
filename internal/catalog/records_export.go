package catalog

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/Bochlab/guildhall/internal/api"
	"github.com/Bochlab/guildhall/internal/cmi5"
	"github.com/Bochlab/guildhall/internal/db"
	"github.com/Bochlab/guildhall/internal/jobs"
)

// The records exports: an Admin's results, the raw xAPI statements of one person, and the identity map
// apart from both. A results or statements export is fixed when it starts: every item it gives is read in one
// REPEATABLE READ snapshot and kept, in order, for a day, so its counts and pages never change and a page asked again is the same. Nothing here changes a
// record, purges or delivers anything; Preview never records, so none of it is Preview's.

// Bounds of an export.
const (
	MaxExportRows   = 500
	MaxExportPeople = 500
	// MaxExportItems bounds one export: a larger one is refused, to be narrowed by its filters.
	MaxExportItems = 200000
)

var (
	// ErrBadExport is an export asked with a filter or cursor Guildhall does not take.
	ErrBadExport = errors.New("that is not an export Guildhall gives")
	// ErrNoExport is an export Guildhall does not keep: never started, or expired a day after it started.
	ErrNoExport = errors.New("no such export: it may have expired, a day after it started; start it again")
)

// exportCursor is where the next page of the identity map starts.
type exportCursor struct {
	Filters string `json:"f"`
	After   int64  `json:"a,omitempty"`
}

func (c exportCursor) encode() string {
	b, _ := json.Marshal(c)
	return base64.RawURLEncoding.EncodeToString(b)
}

func decodeCursor(s, filters string) (exportCursor, error) {
	var c exportCursor
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil || json.Unmarshal(b, &c) != nil || c.Filters != filters || c.After < 0 {
		return exportCursor{}, fmt.Errorf("%w: the cursor is not one this export gave", ErrBadExport)
	}
	return c, nil
}

func fingerprint(kind string, f api.RecordFilters) string {
	at := func(t *time.Time) int64 {
		if t == nil {
			return 0
		}
		return t.UnixNano()
	}
	return fmt.Sprintf("%s/%d/%s/%d/%d/%d", kind, f.Person, f.Course, f.Version, at(f.Since), at(f.Until))
}

func nInt8(v int64) sql.NullInt64   { return sql.NullInt64{Int64: v, Valid: v != 0} }
func nText(v string) sql.NullString { return sql.NullString{String: v, Valid: v != ""} }
func nTime(t *time.Time) db.Time {
	if t == nil {
		return db.Time{}
	}
	return db.At(*t)
}

// exportBlock is how many items one row of record_export_items holds, one to a line; its seq is the last one's number.
const exportBlock = 500

func raw(items []json.RawMessage) [][]byte {
	out := make([][]byte, len(items))
	for i, it := range items {
		out[i] = it
	}
	return out
}

// StartExport makes an export of kind results or statements with filters f, and keeps it for a day: every item, in
// order, read in one snapshot. One that someone was removed under is read again, so that no export holds an erased person.
func (c *Catalog) StartExport(ctx context.Context, kind string, f api.RecordFilters) (api.RecordExport, error) {
	for {
		out, err := c.startExport(ctx, kind, f)
		if !errors.Is(err, errRemovedMeanwhile) {
			return out, err
		}
	}
}

var errRemovedMeanwhile = errors.New("someone was removed while the export was read")

func (c *Catalog) startExport(ctx context.Context, kind string, f api.RecordFilters) (api.RecordExport, error) {
	var out api.RecordExport
	var people db.PeopleUpToRow
	var items []json.RawMessage
	counts := map[string]int{}
	err := c.pool.Snapshot(ctx, func(tx *db.Tx) (err error) {
		q := db.New(tx)
		if people, err = q.PeopleUpTo(ctx, math.MaxInt64); err != nil {
			return err
		}
		switch kind {
		case "results":
			items, err = resultItems(ctx, q, f, counts)
		case "statements":
			items, err = c.statementItems(ctx, q, f, counts)
		default:
			err = fmt.Errorf("%w: an export is of results or statements", ErrBadExport)
		}
		if err == nil && len(items) > MaxExportItems {
			err = fmt.Errorf("%w: more than %d items; narrow it by person, Course or time", ErrBadExport, MaxExportItems)
		}
		return err
	})
	if err != nil {
		return out, err
	}
	fb, _ := json.Marshal(f)
	cb, _ := json.Marshal(counts)
	var blocks []string
	for b := range slices.Chunk(items, exportBlock) {
		blocks = append(blocks, string(bytes.Join(raw(b), []byte("\n"))))
	}
	err = c.pool.Write(ctx, func(q *db.Queries) error {
		if now, err := q.PeopleUpTo(ctx, people.Last); err != nil {
			return err
		} else if now.N != people.N {
			return errRemovedMeanwhile
		}
		if err := q.DeleteExpiredRecordExports(ctx, db.At(c.Now())); err != nil {
			return err
		}
		x, err := q.AddRecordExport(ctx, db.AddRecordExportParams{Kind: kind, Filters: fb, Counts: cb, Total: int32(len(items)), ExpiresAt: db.At(c.Now().Add(24 * time.Hour))})
		if err != nil {
			return err
		}
		for i, b := range blocks {
			if err := q.AddRecordExportItem(ctx, db.AddRecordExportItemParams{ExportID: x.ID, Seq: int32(min((i+1)*exportBlock, len(items))), Body: b}); err != nil {
				return err
			}
		}
		out = api.RecordExport{ID: x.ID, Kind: kind, Filters: f, Counts: counts, Total: len(items), Created: x.CreatedAt.Time, Expires: x.ExpiresAt.Time}
		return nil
	})
	return out, err
}

// Sweeps deletes the exports whose day is over, whether or not anybody starts another. The API stops serving one on time
// by itself.
func (c *Catalog) Sweeps() []jobs.Sweep {
	return []jobs.Sweep{{Name: "expired exports", Every: 10 * time.Minute, Run: func(ctx context.Context) error {
		return c.pool.Write(ctx, func(q *db.Queries) error { return q.DeleteExpiredRecordExports(ctx, db.At(c.Now())) })
	}}}
}

// Exports are the exports still served, the newest first.
func (c *Catalog) Exports(ctx context.Context) ([]api.RecordExport, error) {
	rows, err := db.New(c.pool).ListRecordExports(ctx, db.At(c.Now()))
	if err != nil {
		return nil, err
	}
	out := make([]api.RecordExport, len(rows))
	for i, x := range rows {
		if out[i], err = exportOf(x); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func exportOf(x db.RecordExport) (api.RecordExport, error) {
	out := api.RecordExport{ID: x.ID, Kind: x.Kind, Total: int(x.Total), Created: x.CreatedAt.Time, Expires: x.ExpiresAt.Time}
	if json.Unmarshal(x.Filters, &out.Filters) != nil || json.Unmarshal(x.Counts, &out.Counts) != nil {
		return out, errors.New("an export's filters or counts do not read")
	}
	return out, nil
}

// ExportFile gives write every item of export id, a line each, in order. head is called first, once the export is
// known to be there.
func (c *Catalog) ExportFile(ctx context.Context, id int64, head func(api.RecordExport), write func(lines string) error) error {
	q := db.New(c.pool)
	x, err := q.GetRecordExport(ctx, db.GetRecordExportParams{ID: id, Now: db.At(c.Now())})
	if err != nil {
		return db.NoRow(err, ErrNoExport)
	}
	out, err := exportOf(x)
	if err != nil {
		return err
	}
	head(out)
	for after := int32(0); after < x.Total; {
		rows, err := q.RecordExportItems(ctx, db.RecordExportItemsParams{ExportID: id, After: after, Lim: 1})
		if err != nil {
			return err
		} else if len(rows) == 0 {
			return ErrNoExport // it expired, or a person was erased, meanwhile
		}
		if err := write(rows[0].Body + "\n"); err != nil {
			return err
		}
		after = rows[0].Seq
	}
	return nil
}

// ExportPage is at most limit items (100 by default) of export id after item after.
func (c *Catalog) ExportPage(ctx context.Context, id int64, after, limit int) (api.RecordExportPage, error) {
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, MaxExportRows)
	q := db.New(c.pool)
	x, err := q.GetRecordExport(ctx, db.GetRecordExportParams{ID: id, Now: db.At(c.Now())})
	if err != nil {
		return api.RecordExportPage{}, db.NoRow(err, ErrNoExport)
	}
	out := api.RecordExportPage{Items: []json.RawMessage{}}
	if out.Export, err = exportOf(x); err != nil {
		return out, err
	}
	if after < 0 || after > int(x.Total) {
		return out, fmt.Errorf("%w: after is 0 to %d", ErrBadExport, x.Total)
	}
	rows, err := q.RecordExportItems(ctx, db.RecordExportItemsParams{ExportID: id, After: int32(after), Lim: int32(limit/exportBlock + 2)})
	if err != nil {
		return out, err
	}
	// The items are read apart from the export: another export's start may have deleted it, expired, in between. A
	// page short of what the export holds is that, never its end.
	for _, r := range rows {
		lines := strings.Split(r.Body, "\n")
		first := int(r.Seq) - len(lines) + 1
		for i, line := range lines {
			if n := first + i; n == after+len(out.Items)+1 && len(out.Items) < limit {
				out.Items = append(out.Items, json.RawMessage(line))
				out.Next = n
			}
		}
	}
	if len(out.Items) != min(limit, int(x.Total)-after) {
		return api.RecordExportPage{}, ErrNoExport
	}
	if out.Next >= int(x.Total) {
		out.Next = 0
	}
	out.Complete = out.Next == 0
	return out, nil
}

// resultItems are the rows of a results export with filters f: every Attempt, signed Exam record,
// standing and Campaign completion receipt, in that order, each by ID.
func resultItems(ctx context.Context, q *db.Queries, f api.RecordFilters, counts map[string]int) ([]json.RawMessage, error) {
	var items []json.RawMessage
	add := func(r api.ResultRow) {
		r.Seq = len(items) + 1
		counts[r.Kind]++
		b, _ := json.Marshal(r)
		items = append(items, b)
	}
	attempts, err := q.ExportAttempts(ctx, db.ExportAttemptsParams{PersonID: nInt8(f.Person), CourseID: nInt8(f.Version), Slug: nText(f.Course),
		Since: nTime(f.Since), Until: nTime(f.Until)})
	if err != nil {
		return nil, err
	}
	for _, a := range attempts {
		add(attemptRow(a))
	}
	records, err := q.ExportExamRecords(ctx, db.ExportExamRecordsParams{PersonID: nInt8(f.Person), CourseID: nInt8(f.Version), Slug: nText(f.Course),
		Since: nTime(f.Since), Until: nTime(f.Until)})
	if err != nil {
		return nil, err
	}
	for _, r := range records {
		add(examRecordRow(r))
	}
	standings, err := q.ExportStandings(ctx, db.ExportStandingsParams{PersonID: nInt8(f.Person), CourseID: nInt8(f.Version), Slug: nText(f.Course),
		Since: nTime(f.Since), Until: nTime(f.Until)})
	if err != nil {
		return nil, err
	}
	for _, s := range standings {
		r, err := standingRow(s)
		if err != nil {
			return nil, err
		}
		add(r)
	}
	receipts, err := q.ExportCampaignReceipts(ctx, db.ExportCampaignReceiptsParams{PersonID: nInt8(f.Person), CourseID: nInt8(f.Version), Slug: nText(f.Course),
		Since: nTime(f.Since), Until: nTime(f.Until)})
	if err != nil {
		return nil, err
	}
	for i := 0; i < len(receipts); { // a row for each of its Courses
		j := i + 1
		for j < len(receipts) && receipts[j].ID == receipts[i].ID {
			j++
		}
		add(receiptRow(receipts[i:j]))
		i = j
	}
	return items, nil
}

// receiptRow is a Campaign completion receipt: the Campaign as it was, and the exact versions it was
// completed on, in order.
func receiptRow(rows []db.ExportCampaignReceiptsRow) api.ResultRow {
	x := rows[0]
	r := api.ResultRow{Kind: "campaign_receipt", ID: x.ID, Person: x.PersonID, At: x.CompletedAt.Time.UTC(), State: "completed", Passed: true, Campaign: x.AssignmentID, Versions: []int{}}
	for _, c := range rows {
		r.Courses, r.VersionIDs = append(r.Courses, c.Slug), append(r.VersionIDs, c.CourseID)
		if c.Version != 0 {
			r.Versions = append(r.Versions, int(c.Version))
		}
	}
	return r
}

func attemptRow(a db.ExportAttemptsRow) api.ResultRow {
	r := api.ResultRow{Kind: "attempt", ID: a.ID, Person: a.PersonID, Course: a.Course, VersionID: a.CourseID, Version: int(a.Version), Unit: a.Unit,
		At: a.CreatedAt.Time, State: "grading", Points: int(a.Points), Total: int(a.Total), Passed: a.Passed, Sitting: a.AssignmentID.Int64}
	if a.GradedAt.Valid {
		r.State = "graded"
	}
	return r
}

func examRecordRow(x db.ExportExamRecordsRow) api.ResultRow {
	return api.ResultRow{Kind: "exam_record", ID: x.ID, Person: x.PersonID, Course: x.Course, VersionID: x.CourseID, Version: int(x.Version), Unit: x.Unit,
		At: x.DecidedAt.Time, State: "signed", Points: int(x.Points), Total: int(x.Total), Passed: x.Passed}
}

// standingRow is a registration's standing: satisfied or not, and how many of its AUs are.
func standingRow(s db.ExportStandingsRow) (api.ResultRow, error) {
	var p cmi5.Progress
	if err := json.Unmarshal(s.Progress, &p); err != nil {
		return api.ResultRow{}, err
	}
	r := api.ResultRow{Kind: "standing", ID: s.ID, Person: s.PersonID, Course: s.Slug, VersionID: s.CourseID, Version: int(s.Version),
		Registration: s.Code, At: s.At.Time, State: "not_satisfied", Satisfied: p.Satisfied, Passed: p.Satisfied, Sitting: s.Sitting}
	if p.Satisfied {
		r.State = "satisfied"
	}
	for _, a := range p.AUs {
		if a.Satisfied {
			r.AUs++
		}
	}
	return r, nil
}

// statementItems are the items of person f.Person's statements export: every statement of their registrations, in each
// Course version they have work in (version f.Version alone when it is set), as it is stored, with what it is. Stored in
// [f.Since, f.Until) when they are set.
func (c *Catalog) statementItems(ctx context.Context, q *db.Queries, f api.RecordFilters, counts map[string]int) ([]json.RawMessage, error) {
	if f.Person == 0 {
		return nil, fmt.Errorf("%w: name a person", ErrBadExport)
	}
	if f.Course != "" {
		return nil, fmt.Errorf("%w: name a version, not a Course, in a statements export", ErrBadExport)
	}
	if _, err := q.GetPerson(ctx, f.Person); err != nil {
		return nil, db.NoRow(err, ErrNoMember)
	}
	versions, err := q.PersonExportVersions(ctx, f.Person)
	if err != nil {
		return nil, err
	}
	if f.Version != 0 {
		if _, err := q.GetCourse(ctx, f.Version); err != nil {
			return nil, db.NoRow(err, ErrNoCourse)
		}
		versions = slices.DeleteFunc(versions, func(v int64) bool { return v != f.Version })
	}
	var items []json.RawMessage
	for _, v := range versions {
		p, err := c.playable(ctx, q, v)
		if err != nil {
			return nil, err
		}
		rows, err := q.PersonStatements(ctx, db.PersonStatementsParams{PersonID: f.Person, CourseID: v})
		if err != nil {
			return nil, err
		}
		labels := c.auLabels(ctx, q, v)
		for _, r := range rows {
			if t := r.StoredAt.Time; f.Since != nil && t.Before(*f.Since) || f.Until != nil && !t.Before(*f.Until) {
				continue
			}
			e := p.event(r, labels)
			counts[e.Class]++
			b, err := json.Marshal(api.ExportedStatement{Seq: len(items) + 1, ID: r.ID, Class: e.Class, VersionID: v, Registration: r.Code, Unit: e.Unit, Statement: r.Body})
			if err != nil {
				return nil, err
			}
			items = append(items, b)
		}
	}
	return items, nil
}

// ActorMap is one page of at most limit people (100 by default) of the identity map, after the cursor an earlier
// page gave; only person when it is not 0.
func (c *Catalog) ActorMap(ctx context.Context, person int64, limit int, after string) (api.ActorMap, error) {
	if limit <= 0 {
		limit = 100
	}
	limit = min(limit, MaxExportPeople)
	fp := fingerprint("actors", api.RecordFilters{Person: person})
	cur := exportCursor{Filters: fp}
	if after != "" {
		var err error
		if cur, err = decodeCursor(after, fp); err != nil {
			return api.ActorMap{}, err
		}
	}
	rows, err := db.Or(ctx, c.pool).ExportActors(ctx, db.ExportActorsParams{After: cur.After, PersonID: nInt8(person), Lim: int32(limit + 1)})
	if err != nil {
		return api.ActorMap{}, err
	}
	out := api.ActorMap{People: []api.ActorEntry{}}
	if len(rows) > limit {
		rows = rows[:limit]
		out.Next = exportCursor{Filters: fp, After: rows[limit-1].ID}.encode()
	}
	for _, p := range rows {
		e := api.ActorEntry{Person: p.ID, Email: p.Email, Disabled: p.Disabled}
		if p.Actor != "" {
			e.Actor = &api.XAPIAgent{HomePage: ActorHome, Name: p.Actor}
		}
		out.People = append(out.People, e)
	}
	out.Complete = out.Next == ""
	return out, nil
}
