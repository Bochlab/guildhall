package identity

import (
	"encoding/csv"
	"slices"
	"strings"
)

// Wrong is a line of a list with nobody to invite in it.
type Wrong struct {
	Line      int
	Text, Why string
}

// Emails reads a list of people as pasted, or as a CSV file holds them: every address once, in order, and the lines that
// have none. A line may name several, or say more than the address (Ana Silva <ana@example.com>). Where the first line
// names a column email, that column alone is read, so another one (their manager's address) invites nobody.
func Emails(list string) (emails []string, wrong []Wrong) {
	list = strings.TrimPrefix(strings.ReplaceAll(strings.ReplaceAll(list, "\r\n", "\n"), "\r", "\n"), "\ufeff")
	seen := map[string]bool{}
	comma, column, first := ',', -1, true
	for i, line := range strings.Split(list, "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if first {
			first = false
			for _, c := range ",;\t" {
				if at := slices.IndexFunc(cells(line, c), isEmailTitle); at >= 0 {
					comma, column = c, at
				}
			}
			if column >= 0 {
				continue
			}
		}
		found := 0
		for _, w := range words(line, comma, column) {
			e, err := cleanEmail(w)
			if err != nil {
				wrong = append(wrong, Wrong{i + 1, short(w), "not an email address"})
			} else if !seen[e] {
				seen[e] = true
				emails = append(emails, e)
			}
			found++
		}
		if found == 0 {
			wrong = append(wrong, Wrong{i + 1, short(line), "no email address"})
		}
	}
	return emails, wrong
}

func isEmailTitle(s string) bool {
	s = strings.NewReplacer("-", "", " ", "", "_", "").Replace(strings.ToLower(s))
	return s == "email" || s == "emailaddress" || s == "mail"
}

// cells are the fields of one line of a CSV file.
func cells(line string, comma rune) []string {
	r := csv.NewReader(strings.NewReader(line))
	r.Comma, r.LazyQuotes, r.TrimLeadingSpace = comma, true, true
	out, _ := r.Read()
	return out
}

// words are what a line has that may be an address: the cell of the column, else whatever holds an @.
func words(line string, comma rune, column int) []string {
	if column >= 0 {
		if c := cells(line, comma); column < len(c) && strings.TrimSpace(c[column]) != "" {
			return c[column : column+1]
		}
		return nil
	}
	ws := strings.FieldsFunc(line, func(r rune) bool { return strings.ContainsRune(" \t,;<>\"()\u00a0", r) })
	return slices.DeleteFunc(ws, func(w string) bool { return !strings.Contains(w, "@") })
}

// short is text of the list to show back, cut to what a page has room for.
func short(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) > 80 {
		return string(r[:80]) + "..."
	}
	return string(r)
}
