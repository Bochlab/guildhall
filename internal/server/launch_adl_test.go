//go:build adl

package server_test

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"
)

// ADL's CATAPULT player imports the package Guildhall exports and launches its Range Unit here. The player refuses a statement
// that breaks a rule of cmi5, and SQL LRS one that breaks a rule of xAPI, so what is read from the latter is valid by both
// (test/adl/launch.sh).
func TestAnIndependentLMSLaunchesARangeUnit(t *testing.T) {
	lms, lrs := os.Getenv("GUILDHALL_ADL_LMS"), os.Getenv("GUILDHALL_ADL_LRS")
	if lms == "" {
		t.Skip("run it through scripts/test.sh run test/adl/launch.sh")
	}
	basic := "Basic " + base64.StdEncoding.EncodeToString([]byte("suite:suite"))
	call := func(method, u, auth, kind string, body []byte, out any) {
		t.Helper()
		req, _ := http.NewRequest(method, u, bytes.NewReader(body))
		req.Header.Set("Authorization", auth)
		req.Header.Set("X-Experience-API-Version", "1.0.3")
		req.Header.Set("Content-Type", kind)
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		if res.StatusCode != 200 {
			t.Fatalf("%s %s: %d %s", method, strings.TrimPrefix(u, lms), res.StatusCode, b)
		}
		if err := json.Unmarshal(b, out); err != nil {
			t.Fatal(err)
		}
	}
	asJSON := func(v any) []byte { b, _ := json.Marshal(v); return b }

	a := newUnstartedApp(t)
	a.dialLMS = func(bool) func(context.Context, string, string) (net.Conn, error) { return new(net.Dialer).DialContext }
	a.start()
	admin := a.adminCookie()
	a.approvedKali(admin)
	course := a.privateCourse(admin, "flags", flagCourse())
	a.must(204, a.do("POST", "/api/lms", map[string]any{"name": "CATAPULT", "fetchUrl": lms + "/fetch-url", "endpoint": lms + "/lrs", "private": true, "enabled": true, "maxPeople": 5, "maxRanges": 5}, "Cookie", admin))

	var tenant, auth, imported map[string]any
	call("POST", lms+"/api/v1/tenant", basic, "application/json", asJSON(map[string]any{"code": "guildhall"}), &tenant)
	call("POST", lms+"/api/v1/auth", basic, "application/json", asJSON(map[string]any{"tenantId": tenant["id"], "audience": "guildhall"}), &auth)
	bearer := "Bearer " + auth["token"].(string)
	call("POST", lms+"/api/v1/course", bearer, "application/zip", a.exportOf(admin, course), &imported)

	reg := ""
	launch := func(who, reg string) map[string]any {
		t.Helper()
		body := map[string]any{"actor": map[string]any{"objectType": "Agent", "account": map[string]any{"homePage": "https://campus.example", "name": who}}, "returnUrl": lms + "/done"}
		if reg != "" {
			body["reg"] = reg
		}
		var l map[string]any
		call("POST", fmt.Sprintf("%s/api/v1/course/%v/launch-url/0", lms, imported["id"]), bearer, "application/json", asJSON(body), &l)
		u, err := url.Parse(l["url"].(string))
		if err != nil {
			t.Fatal(err)
		}
		p, q := strings.Split(u.Path, "/"), u.Query()
		return map[string]any{"release": p[2], "unit": p[3], "endpoint": q.Get("endpoint"), "fetch": q.Get("fetch"), "actor": q.Get("actor"),
			"registration": q.Get("registration"), "activityId": q.Get("activityId")}
	}
	open := func() string {
		t.Helper()
		l := launch("kim", reg)
		reg = l["registration"].(string)
		return a.opened(l)
	}
	// arrived is each statement in the LRS for the registration, oldest first: its verb, then whether a score came with it.
	arrived := func() (out []string) {
		var page struct {
			Statements []struct {
				Verb   struct{ ID string }
				Result struct {
					Success *bool
					Score   struct{ Scaled *float64 }
				}
			}
			More string
		}
		call("GET", lrs+"/statements?ascending=true&limit=50&registration="+reg, basic, "application/json", nil, &page)
		if page.More != "" {
			t.Fatal("more than one page of statements")
		}
		for _, s := range page.Statements {
			line := s.Verb.ID[strings.LastIndex(s.Verb.ID, "/")+1:]
			if s.Result.Success != nil {
				line += fmt.Sprintf(" success=%v", *s.Result.Success)
			}
			if s.Result.Score.Scaled != nil {
				line += fmt.Sprintf(" scaled=%v", *s.Result.Score.Scaled)
			}
			out = append(out, line)
		}
		return out
	}
	want := func(what string, lines ...string) {
		t.Helper()
		var got []string
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("%s: the LRS has %v", what, got)
			}
		})
		eventually(t, what, func() bool { got = arrived(); return slices.Equal(got, lines) })
		fmt.Println(what+":", strings.Join(got, ", "))
	}

	kim := open()
	_, root := a.unitRange(kim, "flags", "one")
	a.submitFlags(kim, map[string]string{})
	a.submitFlags(kim, map[string]string{"fixed": "answer-abc", "not-decoy": "other"})
	a.leave(kim)
	failed := []string{"launched", "initialized", "failed success=false scaled=0.5", "terminated"}
	want("a failed Range Unit", failed...)

	kim = open()
	if at := a.submitFlags(kim, allFlags(root)); at["passed"] != true {
		t.Fatalf("the pass: %v", at)
	}
	a.leave(kim)
	want("then a passed one", append(failed, "launched", "initialized", "completed", "passed success=true scaled=0.875", "satisfied", "terminated")...)

	// What proves who a launch is: the player gives nobody's launch data to the token of someone else's launch.
	lee := launch("lee", "")
	state := func(at, auth string) int {
		t.Helper()
		req, _ := http.NewRequest("GET", at+"/activities/state?"+url.Values{"stateId": {"LMS.LaunchData"}, "activityId": {lee["activityId"].(string)},
			"agent": {lee["actor"].(string)}, "registration": {lee["registration"].(string)}}.Encode(), nil)
		req.Header.Set("Authorization", auth)
		req.Header.Set("X-Experience-API-Version", "1.0.3")
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		return res.StatusCode
	}
	token := func(l map[string]any) string {
		t.Helper()
		var got map[string]string
		call("POST", l["fetch"].(string), "", "application/json", nil, &got)
		return "Basic " + got["auth-token"]
	}
	fmt.Println("lee's launch data by the player: with kim's token", state(lms+"/lrs", token(launch("kim", reg))), "and with lee's own", state(lms+"/lrs", token(launch("lee", lee["registration"].(string)))),
		"; by SQL LRS itself, with its one key", state(lrs, basic))
	for _, swap := range [][]string{{"actor"}, {"registration"}, {"actor", "registration"}} {
		l := launch("kim", reg)
		for _, k := range swap {
			l[k] = lee[k]
		}
		r := a.do("POST", "/api/launched", l)
		fmt.Printf("kim's fetch URL with lee's %s: %d %v\n", strings.Join(swap, " and "), r.status, r.body["error"])
		if r.status != 409 || a.count("SELECT count(*) FROM people WHERE lms_name = 'lee'") != 0 {
			t.Errorf("taken")
		}
	}

	_, all := a.list(admin, "/api/lms/1/launches")
	for _, l := range all {
		if l["state"] != "sent" || l["problem"] != "" {
			t.Errorf("a launch as the Admin sees it: %v", l)
		}
	}
	a.opened(launch("lee", lee["registration"].(string))) // and her own opens
}
