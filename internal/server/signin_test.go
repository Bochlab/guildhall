package server_test

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/Bochlab/guildhall/internal/identity"
)

// Sign-in work is bounded: failed logins are limited per client and email, and per email, and password checks, which cost
// memory and CPU on purpose, run a few at a time.

// tryLogin signs in from the address in X-Forwarded-For (empty: none) and returns the status and Retry-After.
func (a *app) tryLogin(email, password, from string) (int, string) {
	a.t.Helper()
	b, _ := json.Marshal(map[string]string{"email": email, "password": password})
	req, _ := http.NewRequest("POST", a.url+"/api/login", bytes.NewReader(b))
	if from != "" {
		req.Header.Set("X-Forwarded-For", from)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	res.Body.Close()
	return res.StatusCode, res.Header.Get("Retry-After")
}

// failTimes fails n logins for email from from, each answered 401.
func (a *app) failTimes(email, from string, n int) {
	a.t.Helper()
	for i := range n {
		if s, _ := a.tryLogin(email, "wrong password!", from); s != 401 {
			a.t.Fatalf("%s failure %d: want 401, got %d", email, i+1, s)
		}
	}
}

// realHash is adminPass hashed at the real cost.
const realHash = "$argon2id$v=19$m=19456,t=2,p=1$wx1gBPA/CHYn/K7wk6iqqw$+jZNi9m1XTvHDp9vKZrelTe5UFeA48lDHx2i3ahHGO8"

// realCost makes each check of a password as slow as it is in Guildhall, for everyone there is, where a test needs
// sign-ins to wait for one another. The other tests hash at a lower cost (TestMain).
func (a *app) realCost() {
	a.t.Helper()
	a.sql("UPDATE people SET password_hash = $1", realHash)
}

func TestAClassroomSignsInFromOneAddress(t *testing.T) {
	t.Parallel()
	a := newApp(t)
	a.adminCookie()
	var emails []string
	for i := range 30 {
		emails = append(emails, fmt.Sprintf("trainee%d@example.com", i))
		a.addPerson(emails[i], false, false)
	}
	a.realCost()
	// The whole class signs in at once from the same address.
	statuses := make([]int, len(emails))
	var wg sync.WaitGroup
	for i, e := range emails {
		wg.Go(func() { statuses[i], _ = a.tryLogin(e, adminPass, "") })
	}
	wg.Wait()
	for i, s := range statuses {
		if s != 200 {
			t.Fatalf("%s at class start: %d", emails[i], s)
		}
	}
	// One mistypes until limited; the rest of the room still signs in.
	a.failTimes(emails[0], "", 10)
	if s, _ := a.tryLogin(emails[0], adminPass, ""); s != 429 {
		t.Fatalf("after 10 failures: want 429, got %d", s)
	}
	for _, e := range emails[1:] {
		if s, _ := a.tryLogin(e, adminPass, ""); s != 200 {
			t.Fatalf("%s after a classmate was limited: %d", e, s)
		}
	}
	// The limit lasts 15 minutes on Guildhall's clock.
	a.later(14 * time.Minute)
	if s, _ := a.tryLogin(emails[0], adminPass, ""); s != 429 {
		t.Fatalf("after 14 minutes: want 429, got %d", s)
	}
	a.later(2 * time.Minute)
	if s, _ := a.tryLogin(emails[0], adminPass, ""); s != 200 {
		t.Fatalf("after 16 minutes: want 200, got %d", s)
	}
}

func TestBehindATrustedProxyEachClientIsLimitedOnItsOwn(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.proxies = "127.0.0.1"
	a.start()
	a.createAdmin()
	a.failTimes(adminEmail, "198.51.100.1", 10)
	if s, _ := a.tryLogin(adminEmail, adminPass, "198.51.100.1"); s != 429 {
		t.Fatalf("the failing client: want 429, got %d", s)
	}
	if s, _ := a.tryLogin(adminEmail, adminPass, "198.51.100.2"); s != 200 {
		t.Fatalf("another client behind the same proxy: want 200, got %d", s)
	}

	// Without a trusted proxy, X-Forwarded-For is a stranger's claim and changes nothing.
	b := newApp(t)
	b.createAdmin()
	b.failTimes(adminEmail, "198.51.100.1", 10)
	if s, _ := b.tryLogin(adminEmail, adminPass, "198.51.100.2"); s != 429 {
		t.Fatalf("a claimed address escaped the limit: %d", s)
	}
}

// proxied is an app that takes each client's address from X-Forwarded-For.
func proxied(t *testing.T) *app {
	t.Helper()
	a := newUnstartedApp(t)
	a.proxies = "127.0.0.1"
	a.start()
	a.createAdmin()
	return a
}

// One machine may use every address of its IPv6 network, so the network is the client.
func TestAnIPv6NetworkIsOneClient(t *testing.T) {
	t.Parallel()
	a := proxied(t)
	for i := range 10 {
		a.failTimes(adminEmail, fmt.Sprintf("2001:db8:1:2:%x::1", i), 1)
	}
	if s, _ := a.tryLogin(adminEmail, adminPass, "[2001:db8:1:2:ffff::9]:4000"); s != 429 {
		t.Fatalf("another address of the network: want 429, got %d", s)
	}
	if s, _ := a.tryLogin(adminEmail, adminPass, "2001:db8:1:3::1"); s != 200 {
		t.Fatalf("another network: want 200, got %d", s)
	}
	// An IPv4 address stays itself when it is written as an IPv6 one.
	a.failTimes(adminEmail, "::ffff:198.51.100.1", 10)
	if s, _ := a.tryLogin(adminEmail, adminPass, "198.51.100.1"); s != 429 {
		t.Fatalf("the same IPv4 address: want 429, got %d", s)
	}
	if s, _ := a.tryLogin(adminEmail, adminPass, "::ffff:198.51.100.2"); s != 200 {
		t.Fatalf("another IPv4 address: want 200, got %d", s)
	}
}

// Who has many addresses cannot go on guessing one person's password, nor lock that person out where they sign in from.
func TestAnEmailAttackedFromManyAddresses(t *testing.T) {
	t.Parallel()
	a := proxied(t)
	const home, hotel = "198.51.100.7", "2001:db8:77::1"
	attack := func(email string) {
		t.Helper()
		for i := range 10 {
			a.failTimes(email, fmt.Sprintf("203.0.113.%d", i), 5)
		}
	}
	signsIn := func(when, from string, want int) {
		t.Helper()
		if s, _ := a.tryLogin(adminEmail, adminPass, from); s != want {
			t.Fatalf("%s, from %s: want %d, got %d", when, from, want, s)
		}
	}
	signsIn("before", home, 200)
	attack(adminEmail)
	signsIn("under attack", hotel, 429)
	signsIn("under attack", home, 200)
	// An email nobody has is limited the same, so the limit tells nobody who has an account.
	attack("nobody@example.com")
	if s, _ := a.tryLogin("nobody@example.com", adminPass, hotel); s != 429 {
		t.Fatalf("an unknown email under attack: want 429, got %d", s)
	}
	// Failures where the person signs in are theirs, and count there alone.
	a.failTimes(adminEmail, home, 10)
	signsIn("after ten failures there", home, 429)

	a.later(16 * time.Minute)
	signsIn("after the attack", hotel, 200)

	a.start() // which forgets the failures, not where people sign in from
	attack(adminEmail)
	signsIn("under attack after a restart", home, 200)

	a.later(31 * 24 * time.Hour)
	attack(adminEmail)
	signsIn("under attack, a month since the last sign-in", home, 429)
}

func TestSignInStaysUpWhenPasswordChecksAreSaturated(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.signInLimits = &identity.SignInLimits{Hashes: 1, Waiting: 1, Wait: 20 * time.Millisecond, Buckets: 1000}
	a.start()
	a.createAdmin()
	a.realCost()
	var mu sync.Mutex
	got := map[int]int{}
	retry := ""
	var wg sync.WaitGroup
	for range 40 {
		wg.Go(func() {
			s, ra := a.tryLogin(adminEmail, "wrong password!", "")
			mu.Lock()
			got[s]++
			if s == 503 {
				retry = ra
			}
			mu.Unlock()
		})
	}
	wg.Wait()
	if got[503] == 0 || got[401]+got[503] != 40 {
		t.Fatalf("a saturated burst: %v", got)
	}
	if retry == "" {
		t.Fatal("a busy answer gave no Retry-After")
	}
	// A busy answer checked no password, so it counts as no failure.
	if got[401] >= 10 {
		t.Fatalf("too few busy answers to tell: %v", got)
	}
	ok := false
	for range 50 {
		s, _ := a.tryLogin(adminEmail, adminPass, "")
		if s == 200 {
			ok = true
			break
		}
		if s != 503 {
			t.Fatalf("the right password after the burst: %d (%v)", s, got)
		}
		time.Sleep(50 * time.Millisecond)
	}
	if !ok {
		t.Fatal("the right password stayed busy")
	}
}

func TestAFullLimiterKeepsLockedAndPartlyUsedLimits(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.signInLimits = &identity.SignInLimits{Hashes: 4, Waiting: 64, Wait: 10 * time.Second, Buckets: 20}
	a.start()
	a.createAdmin()
	const partly = "partly@example.com"
	a.failTimes(adminEmail, "", 10)
	a.failTimes(partly, "", 5)
	// A flood of new names, far past what the limiter keeps, forgets the one-off failures first.
	for i := range 60 {
		a.failTimes(fmt.Sprintf("flood%d@example.com", i), "", 1)
	}
	if s, _ := a.tryLogin(adminEmail, adminPass, ""); s != 429 {
		t.Fatalf("a locked limit after the flood: want 429, got %d", s)
	}
	// The first one-off name was forgotten: it takes ten new failures to limit it again, not nine.
	a.failTimes("flood0@example.com", "", 9)
	if s, _ := a.tryLogin("flood0@example.com", "wrong password!", ""); s != 401 {
		t.Fatalf("a one-off failure was kept past the limiter's size: got %d", s)
	}
	a.failTimes(partly, "", 5)
	if s, _ := a.tryLogin(partly, "wrong password!", ""); s != 429 {
		t.Fatalf("a partly used limit was forgotten in the flood: got %d", s)
	}
}

// A sign-in that waited for a password check meets the limit as it stands when its turn comes.
func TestQueuedSignInsMeetTheLimitWhenTheirTurnComes(t *testing.T) {
	t.Parallel()
	a := newUnstartedApp(t)
	a.signInLimits = &identity.SignInLimits{Hashes: 1, Waiting: 20, Wait: 30 * time.Second, Buckets: 1000}
	a.start()
	a.createAdmin()
	a.addPerson("classmate@example.com", false, false)
	a.realCost()
	a.failTimes(adminEmail, "", 9)
	var mu sync.Mutex
	got := map[int]int{}
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() {
			s, _ := a.tryLogin(adminEmail, "wrong password!", "")
			mu.Lock()
			got[s]++
			mu.Unlock()
		})
	}
	wg.Wait()
	if got[401] != 1 || got[429] != 5 {
		t.Fatalf("six wrong passwords queued at the ninth failure: want one checked (401) and five limited (429), got %v", got)
	}
	if s, _ := a.tryLogin("classmate@example.com", adminPass, ""); s != 200 {
		t.Fatalf("a classmate on the same address: %d", s)
	}
}
