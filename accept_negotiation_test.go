package restful

import "testing"

// A quality of 0 means "not acceptable" (RFC 9110 section 12.4.2), so a
// route producing only that type must not match, even when a wildcard range
// with a positive quality is also present: the most specific range wins.
func TestMatchesAcceptQualityZero(t *testing.T) {
	r := Route{Produces: []string{"application/json"}}
	if r.matchesAccept("application/json;q=0") {
		t.Errorf("q=0 should not match")
	}
	if r.matchesAccept("application/json;q=0, */*;q=0.5") {
		t.Errorf("specific q=0 should win over wildcard")
	}
	if r.matchesAccept("*/*;q=0") {
		t.Errorf("wildcard q=0 should not match")
	}
	if !r.matchesAccept("application/json;q=0.5, */*;q=0") {
		t.Errorf("specific positive quality should win over wildcard q=0")
	}
	if !r.matchesAccept("text/html, application/json;q=0.9") {
		t.Errorf("positive quality should match")
	}
}

func TestMatchesAcceptTypeWildcardAndCase(t *testing.T) {
	r := Route{Produces: []string{"application/json"}}
	if !r.matchesAccept("application/*") {
		t.Errorf("type wildcard should match")
	}
	if r.matchesAccept("text/*") {
		t.Errorf("other type wildcard should not match")
	}
	if r.matchesAccept("application/*;q=0, */*;q=0.5") {
		t.Errorf("type wildcard q=0 should win over */*")
	}
	if !r.matchesAccept("Application/JSON") {
		t.Errorf("media types are case-insensitive")
	}
	if !r.matchesAccept("APPLICATION/*;Q=0.5") {
		t.Errorf("media range and q parameter are case-insensitive")
	}
}

func TestMatchesContentTypeWildcardAndCase(t *testing.T) {
	r := Route{Consumes: []string{"application/*"}}
	if !r.matchesContentType("application/json; charset=UTF-8") {
		t.Errorf("consumes type wildcard should match")
	}
	if r.matchesContentType("text/plain") {
		t.Errorf("consumes type wildcard should not match other type")
	}
	r2 := Route{Consumes: []string{"application/json"}}
	if !r2.matchesContentType("Application/JSON; charset=UTF-8") {
		t.Errorf("content type is case-insensitive")
	}
}

func TestMatchesAcceptWildcardProduces(t *testing.T) {
	any := Route{Produces: []string{"*/*"}}
	if any.matchesAccept("*/*;q=0") {
		t.Errorf("wildcard produces should not match wildcard q=0")
	}
	if !any.matchesAccept("application/json;q=0, */*;q=0.5") {
		t.Errorf("wildcard produces can satisfy */* with another type")
	}
	app := Route{Produces: []string{"application/*"}}
	if app.matchesAccept("application/*;q=0, */*;q=0.5") {
		t.Errorf("application/* produces excluded by application/*;q=0")
	}
	if !app.matchesAccept("application/json;q=0.5, */*;q=0") {
		t.Errorf("exact acceptable type inside application/* should match")
	}
	if app.matchesAccept("text/plain") {
		t.Errorf("application/* produces should not match text/plain")
	}
}

func TestMatchesAcceptQualityParsing(t *testing.T) {
	r := Route{Produces: []string{"text/plain"}}
	if r.matchesAccept("text/plain;format=flowed;q=0") {
		t.Errorf("q after another parameter should be honored")
	}
	if !r.matchesAccept("text/plain ; q = 0.5") {
		t.Errorf("whitespace around separators should be tolerated")
	}
	if r.matchesAccept("text/plain;q=banana") {
		t.Errorf("unparseable q should drop the range")
	}
	if r.matchesAccept("") {
		t.Errorf("empty Accept should not match a concrete type")
	}
}
