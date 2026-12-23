package lms

import "testing"

// What a launch names is compared as it stands, so nothing two programs could read differently gets past the list.
func TestAnAddressIsUnderAnotherOnlyBySchemeHostPortAndPath(t *testing.T) {
	const allowed = "https://lms.example/cmi5"
	for raw, want := range map[string]bool{
		"https://lms.example/cmi5":                     true,
		"https://lms.example/cmi5/":                    true,
		"https://LMS.example:443/cmi5/fetch/1?k=a%2Fb": true,
		"http://lms.example/cmi5/fetch":                false,
		"https://lms.example:8443/cmi5/fetch":          false,
		"https://lms.example/cmi5x/fetch":              false,
		"https://lms.example/":                         false,
		"https://lms.example.evil.example/cmi5/":       false,
		"https://evil.example/cmi5/":                   false,
		"https://lms.example@evil.example/cmi5/":       false,
		"https://user@lms.example/cmi5/":               false,
		"https://lms.example/cmi5/../admin":            false,
		"https://lms.example/cmi5/%2e%2e/admin":        false,
		"https://lms.example/cmi5/%2E./admin":          false,
		"https://lms.example/cmi5/a%2fb":               false,
		"https://lms.example/cmi5/%252e%252e/admin":    false,
		"https://lms.example/cmi5\\..\\admin":          false,
		"https://lms.example/cmi5//evil.example":       false,
		"https://lms.example/cmi5/..;/admin":           false,
		"https://lms.example/cmi5/a;b":                 false,
		"https://lms.example/cmi5/a%3Bb":               false,
		"https://lms.example/cmi5/a?k=1;2":             true,
		"https://lms.example/cmi5/#x":                  false,
		"https://lms.example./cmi5/":                   false,
		"//lms.example/cmi5/":                          false,
		"/cmi5/":                                       false,
		"file:///cmi5/":                                false,
		"https:lms.example/cmi5":                       false,
		"https://lms.example/cmi5/\nx":                 false,
		"":                                             false,
	} {
		if got := under(allowed, raw); got != want {
			t.Errorf("%q under %s: %v", raw, allowed, got)
		}
	}
	if !under("https://lms.example", "https://lms.example/anything") || under("https://lms.example", "https://lms.example.evil.example/") {
		t.Error("a whole host")
	}
}
