package catalog

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/Bochlab/guildhall/internal/api"
)

var criterionKey = regexp.MustCompile("^[a-z0-9][a-z0-9_-]{0,63}$")

func rubricText(s string, limit int) bool {
	return strings.TrimSpace(s) != "" && !strings.ContainsRune(s, 0) && utf8.RuneCountInString(s) <= limit
}

func validateRubric(r api.CampaignRubric, courses []string) error {
	if !rubricText(r.Instructions, 4000) || r.PassMark < 1 || r.PassMark > 100 {
		return errors.New("provide instructions of up to 4000 characters and a pass mark from 1 to 100")
	}
	if len(r.Gates) > 20 {
		return errors.New("use at most 20 sign-off requirements")
	}
	for i, g := range r.Gates {
		if !rubricText(g, 500) || slices.Contains(r.Gates[:i], g) {
			return errors.New("give each sign-off requirement a distinct description of up to 500 characters")
		}
	}
	weight := 0
	keys := map[string]bool{}
	units := map[[2]string]bool{}
	for _, s := range r.Sections {
		if !rubricText(s.Title, 160) || s.Weight < 1 || s.Weight > 100 || s.Minimum < 0 || s.Minimum > 100 || len(s.Criteria) == 0 {
			return errors.New("each section needs a title, a positive weight, a minimum from 0 to 100 and at least one criterion")
		}
		weight += s.Weight
		for _, c := range s.Criteria {
			if !criterionKey.MatchString(c.Key) || keys[c.Key] || len(keys) >= 100 {
				return errors.New("use at most 100 criteria with distinct short keys in lowercase letters, digits, underscores and hyphens")
			}
			keys[c.Key] = true
			if !rubricText(c.Title, 160) || !rubricText(c.Guide, 1000) || c.Max < 1 || c.Max > 10000 {
				return fmt.Errorf("%s needs a title, assessment guidance and a maximum from 1 to 10000", c.Key)
			}
			switch c.Source {
			case "manual":
				if c.Course != "" || c.Unit != "" || c.Required {
					return fmt.Errorf("%s is manual and cannot require a Unit result", c.Key)
				}
			case "quiz", "range":
				ref := [2]string{c.Course, c.Unit}
				if !slices.Contains(courses, c.Course) || !rubricText(c.Unit, 128) || units[ref] {
					return fmt.Errorf("%s must refer to a distinct Unit in this Campaign", c.Key)
				}
				units[ref] = true
			default:
				return fmt.Errorf("%s must use manual, quiz or range", c.Key)
			}
		}
	}
	if weight != 100 {
		return errors.New("section weights must add to 100")
	}
	return nil
}

// A missing score is pending, even where its contribution cannot change the outcome.
// Keep full precision for threshold decisions. Only the displayed total is rounded.
func markPortfolio(r api.CampaignRubric, input api.MarkingRequest, automatic map[string]float64) (api.CampaignMark, error) {
	var empty api.CampaignMark
	if utf8.RuneCountInString(input.Feedback) > 4000 || strings.ContainsRune(input.Feedback, 0) {
		return empty, errors.New("feedback must be plain text of up to 4000 characters")
	}
	if len(input.Gates) != len(r.Gates) && (input.Release || len(input.Gates) != 0) {
		return empty, errors.New("review each sign-off requirement")
	}
	m := api.CampaignMark{Marks: map[string]float64{}, Complete: true, Feedback: input.Feedback, Released: input.Release, Gates: make([]bool, len(r.Gates))}
	copy(m.Gates, input.Gates)
	eligible := !slices.Contains(m.Gates, false)
	count := 0
	for _, s := range r.Sections {
		var sum, max float64
		for _, c := range s.Criteria {
			max += float64(c.Max)
			score, ok := automatic[c.Key]
			if c.Source == "manual" {
				score, ok = input.Marks[c.Key]
				if ok {
					count++
					if score*4 != math.Trunc(score*4) {
						return empty, fmt.Errorf("use quarter points for %s", c.Key)
					}
				}
			}
			if !ok {
				m.Complete = false
				continue
			}
			if math.IsNaN(score) || score < 0 || score > float64(c.Max) {
				return empty, fmt.Errorf("%s must be between 0 and %d", c.Key, c.Max)
			}
			m.Marks[c.Key] = score
			sum += score
			if c.Required && score < float64(c.Max) {
				eligible = false
			}
		}
		if 100*sum/max+1e-10 < float64(s.Minimum) {
			eligible = false
		}
		m.Total += float64(s.Weight) * sum / max
	}
	if count != len(input.Marks) {
		return empty, errors.New("only scores for manual criteria may be entered")
	}
	m.Passed = m.Complete && eligible && m.Total+1e-10 >= float64(r.PassMark)
	m.Total = math.Round(m.Total*100) / 100
	return m, nil
}
