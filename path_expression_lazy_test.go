package restful

import (
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"sync"
	"testing"
)

func clearMatcherTestCache(paths ...string) func() {
	expressions := make([]string, len(paths))
	for i, p := range paths {
		expression, _, _, _, _ := templateToRegularExpression(p)
		expressions[i] = expression
		regexpCache.Delete(expression)
	}
	return func() {
		for _, expression := range expressions {
			regexpCache.Delete(expression)
		}
	}
}

func TestPathMatcherLazy(t *testing.T) {
	const first = "/lazy-match-606/special.+/{id}"
	const same = "/lazy-match-606/special.+/{name}"
	const other = "/lazy-match-606/other/{tail:*}"
	defer clearMatcherTestCache(first, same, other)()
	a, err := newPathExpression(first)
	if err != nil {
		t.Fatal(err)
	}
	b, err := newPathExpression(same)
	if err != nil {
		t.Fatal(err)
	}
	c, err := newPathExpression(other)
	if err != nil {
		t.Fatal(err)
	}
	if a.Matcher != b.Matcher || a.Matcher == c.Matcher {
		t.Fatal("cache identity mismatch")
	}
	if a.Matcher.compiled != nil || c.Matcher.compiled != nil {
		t.Fatal("ordinary paths retained compiled regexps at registration")
	}
	want := []string{"/lazy-match-606/special.+/é", "é", ""}
	const workers = 32
	var wg sync.WaitGroup
	results := make(chan *regexp.Regexp, workers)
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		go func() {
			defer wg.Done()
			if got := a.Matcher.FindStringSubmatch(want[0]); !reflect.DeepEqual(got, want) {
				t.Errorf("match %q, want %q", got, want)
			}
			results <- a.Matcher.regexp()
		}()
	}
	wg.Wait()
	close(results)
	for got := range results {
		if got != a.Matcher.regexp() {
			t.Fatal("distinct compiled regexps")
		}
	}
	if b.Matcher.regexp() != a.Matcher.regexp() {
		t.Fatal("same template lost compiled cache")
	}
	if c.Matcher.compiled != nil {
		t.Fatal("unrelated matcher compiled")
	}
	if got := c.Matcher.FindStringSubmatch("/lazy-match-606/other/a/b"); len(got) < 2 || got[1] != "a/b" {
		t.Fatalf("wildcard match %q", got)
	}
}
func TestPathMatcherCustomAndInvalid(t *testing.T) {
	const customPath = "/lazy-custom-606/{id:[a-z]+}"
	const plainPath = "/lazy-alias-606/{id:*}"
	const aliasPath = "/lazy-alias-606/{name:.*}"
	defer clearMatcherTestCache(customPath, plainPath, aliasPath)()
	custom, err := newPathExpression(customPath)
	if err != nil {
		t.Fatal(err)
	}
	if custom.Matcher.compiled == nil {
		t.Fatal("custom regex not eagerly compiled")
	}
	if got := custom.Matcher.FindStringSubmatch("/lazy-custom-606/abc"); len(got) < 2 || got[1] != "abc" {
		t.Fatalf("custom match %q", got)
	}
	plain, err := newPathExpression(plainPath)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Matcher.compiled != nil {
		t.Fatal("plain alias compiled prematurely")
	}
	alias, err := newPathExpression(aliasPath)
	if err != nil {
		t.Fatal(err)
	}
	if alias.Matcher != plain.Matcher || alias.Matcher.compiled == nil {
		t.Fatal("eager alias must realize shared matcher")
	}
	for _, path := range []string{"/lazy-invalid-606/\xff", "/lazy-invalid-606/{id:[}", "/lazy-invalid-606/{id:a{1001}}"} {
		expression, _, _, _, _ := templateToRegularExpression(path)
		_, want := regexp.Compile(expression)
		if want == nil {
			t.Fatalf("test fixture %q compiled; fix malformed template", path)
		}
		if _, got := newPathExpression(path); got == nil || got.Error() != want.Error() {
			t.Errorf("registration %q: %v, want %v", path, got, want)
		}
	}
}

func TestPathMatcherRouterIntegration(t *testing.T) {
	const root = "/lazy-router-606"
	const route = "/item-606/{name}"
	defer clearMatcherTestCache(root, route)()
	service := new(WebService).Path(root)
	service.Route(service.GET(route).To(lazyRouterWriteName))
	container := NewContainer()
	container.Add(service)
	requestPath := root + "/item-606/example"
	check := func() {
		t.Helper()
		w := httptest.NewRecorder()
		container.ServeHTTP(w, httptest.NewRequest(http.MethodGet, requestPath, nil))
		if w.Code != http.StatusOK || w.Body.String() != "example" {
			t.Fatalf("request %d %q", w.Code, w.Body.String())
		}
	}
	matcher := service.Routes()[0].pathExpr.Matcher
	if service.pathExpr.Matcher.compiled != nil || matcher.compiled != nil {
		t.Fatal("registration compiled plain paths")
	}
	check()
	if service.pathExpr.Matcher.compiled != nil || matcher.compiled != nil {
		t.Fatal("CurlyRouter compiled unused paths")
	}
	container.Router(RouterJSR311{})
	check()
	if service.pathExpr.Matcher.compiled == nil || matcher.compiled == nil {
		t.Fatal("regex router did not compile paths")
	}
}

func lazyRouterWriteName(req *Request, res *Response) {
	_, _ = res.Write([]byte(req.PathParameter("name")))
}
