// Package cmi5 is Guildhall's cmi5 LMS and the xAPI record store behind it: registrations, sessions, documents, statements,
// moveOn and satisfied. The Records it keeps are the database for a person's Course and memory for a staff Preview, so
// both follow one copy of each rule. A caller holds a Registration for one transaction: what it
// changes, the statements and the caller's own writes are kept together or not at all.
//
// The numbers of the rules, such as 9.3.0.0-6, are those of the ADL requirements list for cmi5 Quartz.
package cmi5

import (
	"fmt"
	"slices"
	"strings"
)

// The cmi5 moveOn rules.
const (
	Completed          = "Completed"
	Passed             = "Passed"
	CompletedAndPassed = "CompletedAndPassed"
	CompletedOrPassed  = "CompletedOrPassed"
	NotApplicable      = "NotApplicable"
)

// The launch modes.
const (
	Normal = "Normal"
	Browse = "Browse"
	Review = "Review"
)

// Space is where the LMS's own activity IDs are: of every course, block and AU Guildhall ever launched.
const Space = "https://guildhall.invalid/cmi5/lms/"

// Course is a Course version as its package describes it, with the activity ID the LMS gives each of its units.
type Course struct {
	ID        string // the LMS's
	Publisher string // the publisher's, from cmi5.xml
	AUs       []AU
	// Foreign holds the publisher IDs of other versions of the Course, true for an AU's: an AU reports on none of them.
	Foreign map[string]bool
	blocks  []string // publisher IDs, in outline order
}

// AU is one assignable unit of a Course, in outline order.
type AU struct {
	ID          string // the LMS's; made by New
	Publisher   string
	MoveOn      string
	Mastery     *float64
	Parameters  string   // launchParameters
	Entitlement string   // entitlementKey
	Blocks      []string // the publisher IDs of the blocks it is in, outermost first
}

// New is the Course the publisher names publisher, with aus; key tells it from every other Course version, so the
// activity IDs made from it are its own and the same at every launch.
func New(key, publisher string, aus []AU) *Course {
	c := &Course{ID: Space + key, Publisher: publisher, AUs: slices.Clone(aus)}
	seen := map[string]bool{} // a publisher may name thousands
	for i := range c.AUs {
		c.AUs[i].ID = fmt.Sprintf("%s/au/%d", c.ID, i)
		for _, b := range c.AUs[i].Blocks {
			if !seen[b] {
				seen[b] = true
				c.blocks = append(c.blocks, b)
			}
		}
	}
	return c
}

// block is the LMS's activity ID of the block the publisher names id.
func (c *Course) block(id string) string {
	return fmt.Sprintf("%s/block/%d", c.ID, slices.Index(c.blocks, id))
}

// Unit is what of the Course the activity ID id names: "course", "block" or "au" with its index, or "".
func (c *Course) Unit(id string) (kind string, au int) {
	rest, ok := strings.CutPrefix(id, c.ID)
	switch {
	case !ok:
	case rest == "":
		return "course", -1
	case strings.HasPrefix(rest, "/block/"):
		return "block", -1
	default:
		if i := slices.IndexFunc(c.AUs, func(a AU) bool { return a.ID == id }); i >= 0 {
			return "au", i
		}
	}
	return "", -1
}

// Met is whether moveOn is met by an AU completed and passed.
func Met(moveOn string, completed, passed bool) bool {
	switch moveOn {
	case Completed:
		return completed
	case Passed:
		return passed
	case CompletedAndPassed:
		return completed && passed
	case CompletedOrPassed:
		return completed || passed
	}
	return true
}
