package server_test

import (
	"fmt"
	"testing"
)

// A profile says of somebody what the chart says, in one place, to whoever looks at their Organization. How far they are is
// told to them and to whoever decides about them, and a second Organization of theirs stays its own.
func TestAProfileTellsNoMoreThanTheChart(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.start()
	admin := a.adminCookie()
	soc := a.organization(admin, "SOC", "ann@example.com")
	lab := a.organization(admin, "Lab", "leo@example.com")
	role, other, hidden := soc.role("Analyst"), soc.role("Hunter"), lab.role("Chemist")
	sam, samC := soc.into(role, "sam@example.com")
	if _, got := a.several(soc.owner, soc.at("/people"), map[string]any{"do": "assign", "targetId": other, "people": chosen(sam)}); got[0]["done"] != true {
		t.Fatal(got)
	}
	lab.into(hidden, "sam@example.com")
	_, mia := soc.member("mia@example.com")
	_, tom := soc.trainer("tom@example.com", role)
	path := fmt.Sprintf("/api/org/people/%v/profile", sam)
	// says is each qualification on the page, with a + where it says how far they are and a ! where it opens.
	says := func(cookie string) string {
		t.Helper()
		out := ""
		for _, x := range sliceOf(a.must(200, a.do("GET", path, nil, "Cookie", cookie))["roles"]) {
			x := x.(map[string]any)
			out += fmt.Sprint(x["organization"], " ", x["name"])
			if x["standing"] != nil {
				out += "+"
			}
			if x["opens"] == true {
				out += "!"
			}
			out += " "
		}
		return out
	}
	for name, x := range map[string]struct{ cookie, want string }{
		"somebody beside them":  {mia, "SOC Analyst SOC Hunter "},
		"a trainer of one role": {tom, "SOC Analyst+! SOC Hunter "},
		"the Owner":             {soc.owner, "SOC Analyst+! SOC Hunter+! "},
		"themself":              {samC, "Lab Chemist+ SOC Analyst+ SOC Hunter+ "},
		"the other Owner":       {lab.owner, "Lab Chemist+! "},
	} {
		if got := says(x.cookie); got != x.want {
			t.Errorf("%s reads %q, not %q", name, got, x.want)
		}
	}
	stranger := a.addPerson("zoe@example.com", false, false)
	if r := a.do("GET", path, nil, "Cookie", stranger); r.status != 403 {
		t.Errorf("somebody in no Organization: %d", r.status)
	}
	if r := a.do("GET", fmt.Sprintf("/api/org/people/%v/profile", a.personID(admin, "zoe@example.com")), nil, "Cookie", mia); r.status != 404 {
		t.Errorf("somebody of no Organization is found: %d", r.status)
	}
	// Who cannot sign in is there for those who run it alone.
	a.must(200, a.do("POST", fmt.Sprintf("/api/people/%v", sam), map[string]any{"disabled": true}, "Cookie", admin))
	if r := a.do("GET", path, nil, "Cookie", mia); r.status != 404 {
		t.Errorf("a disabled person is shown: %d", r.status)
	}
	if r := a.must(200, a.do("GET", path, nil, "Cookie", soc.owner)); r["disabled"] != true {
		t.Errorf("their Owner is not told: %v", r)
	}
}
