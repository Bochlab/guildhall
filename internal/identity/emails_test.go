package identity

import (
	"fmt"
	"testing"
)

func TestEmailsOfAList(t *testing.T) {
	for name, c := range map[string]struct{ list, emails, wrong string }{
		"one to a line":           {"Ana@Example.com\n\n  ben@example.com \n", "[ana@example.com ben@example.com]", "[]"},
		"twice":                   {"ana@example.com\nANA@example.com", "[ana@example.com]", "[]"},
		"from a mail program":     {`"Silva, Ana" <ana@example.com>; Ben <ben@example.com>, cy@example.com`, "[ana@example.com ben@example.com cy@example.com]", "[]"},
		"a sheet with no titles":  {"Ana\tSilva\tana@example.com\r\nBen\tOkoro\tben@example.com\r\n", "[ana@example.com ben@example.com]", "[]"},
		"a CSV with titles":       {"\ufeffName,E-mail,Manager\n\"Silva, Ana\",ana@example.com,boss@example.com\nBen,ben@example.com,boss@example.com\n", "[ana@example.com ben@example.com]", "[]"},
		"with semicolons":         {"Name;Email address\nAna;ana@example.com\nBen;\n", "[ana@example.com]", "[{3 Ben; no email address}]"},
		"one title":               {"email\nana@example.com", "[ana@example.com]", "[]"},
		"lines with nobody":       {"Evening intake\nana@example.com\nana@\nben at example.com", "[ana@example.com]", "[{1 Evening intake no email address} {3 ana@ not an email address} {4 ben at example.com no email address}]"},
		"nothing":                 {" \n\n", "[]", "[]"},
		"a row short of a column": {"name,email\nAna", "[]", "[{2 Ana no email address}]"},
	} {
		emails, wrong := Emails(c.list)
		if got := fmt.Sprint(emails); got != c.emails {
			t.Errorf("%s: emails %s, want %s", name, got, c.emails)
		}
		if got := fmt.Sprint(wrong); got != c.wrong {
			t.Errorf("%s: wrong lines %s, want %s", name, got, c.wrong)
		}
	}
}
