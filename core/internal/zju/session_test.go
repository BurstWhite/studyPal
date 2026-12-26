package zju

import (
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
)

func mustURL(t *testing.T, text string) *url.URL {
	t.Helper()
	u, err := url.Parse(text)
	if err != nil {
		t.Fatal(err)
	}
	return u
}

func TestDomainCookiesReachSubdomainsHostCookiesDoNot(t *testing.T) {
	var j jar
	j.store([]string{"sso=1; Domain=zju.edu.cn; Path=/"}, mustURL(t, "https://zjuam.zju.edu.cn/cas/login"))
	j.store([]string{"JSESSIONID=abc; Path=/jwglxt"}, mustURL(t, "https://zdbk.zju.edu.cn/jwglxt/x"))

	cases := map[string]string{
		"https://courses.zju.edu.cn/api/todos":       "sso=1",
		"https://zdbk.zju.edu.cn/jwglxt/kbcx/a.html": "sso=1; JSESSIONID=abc",
		"https://zdbk.zju.edu.cn/other":              "sso=1",
		"https://notzju.edu.cn/":                     "",
		"https://evilzju.edu.cn/":                    "",
	}
	for address, want := range cases {
		if got := j.header(mustURL(t, address)); got != want {
			t.Errorf("header(%s) = %q, want %q", address, got, want)
		}
	}
}

func TestCookieWithoutPathIsSentToTheWholeHost(t *testing.T) {
	var j jar
	j.store([]string{"a=1"}, mustURL(t, "https://zdbk.zju.edu.cn/jwglxt/xtgl/login"))
	if got := j.header(mustURL(t, "https://zdbk.zju.edu.cn/")); got != "a=1" {
		t.Errorf("root = %q, want a=1", got)
	}
	if got := j.header(mustURL(t, "https://zdbk.zju.edu.cn/anything/else")); got != "a=1" {
		t.Errorf("other path = %q, want a=1", got)
	}
}

func TestCookieWithAPathIsOnlySentUnderIt(t *testing.T) {
	var j jar
	j.store([]string{"JSESSIONID=abc; Path=/jwglxt"}, mustURL(t, "https://zdbk.zju.edu.cn/jwglxt/x"))
	if got := j.header(mustURL(t, "https://zdbk.zju.edu.cn/")); got != "" {
		t.Errorf("root = %q, want none", got)
	}
	// /jwglxtx is not under /jwglxt.
	if got := j.header(mustURL(t, "https://zdbk.zju.edu.cn/jwglxtx/a")); got != "" {
		t.Errorf("sibling path = %q, want none", got)
	}
	if got := j.header(mustURL(t, "https://zdbk.zju.edu.cn/jwglxt")); got != "JSESSIONID=abc" {
		t.Errorf("the path itself = %q", got)
	}
}

func TestDomainAttributeWithALeadingDotMatchesSubdomains(t *testing.T) {
	var j jar
	j.store([]string{"sso=1; Domain=.zju.edu.cn"}, mustURL(t, "https://zjuam.zju.edu.cn/"))
	if got := j.header(mustURL(t, "https://identity.zju.edu.cn/auth")); got != "sso=1" {
		t.Errorf("header = %q", got)
	}
}

func TestLaterValueReplacesEarlierAndExpiryDeletes(t *testing.T) {
	var j jar
	at := mustURL(t, "https://courses.zju.edu.cn/")
	j.store([]string{"session=old"}, at)
	j.store([]string{"session=new"}, at)
	if got := j.header(at); got != "session=new" {
		t.Errorf("after replacing: %q", got)
	}
	j.store([]string{"session=x; Max-Age=0"}, at)
	if got := j.header(at); got != "" {
		t.Errorf("after Max-Age=0: %q", got)
	}
	j.store([]string{"session=y"}, at)
	j.store([]string{"session=y; Expires=Thu, 01 Jan 1970 00:00:00 GMT"}, at)
	if got := j.header(at); got != "" {
		t.Errorf("after a past Expires: %q", got)
	}
	j.store([]string{"session=z; Max-Age=3600"}, at)
	if got := j.header(at); got != "session=z" {
		t.Errorf("a future Max-Age was not kept: %q", got)
	}
}

func TestEmptyValueDeletesACookie(t *testing.T) {
	var j jar
	at := mustURL(t, "https://courses.zju.edu.cn/")
	j.store([]string{"session=S1"}, at)
	j.store([]string{"session="}, at)
	if got := j.header(at); got != "" {
		t.Errorf("header = %q, want none", got)
	}
}

func TestCookiesOfDifferentDomainsDoNotMix(t *testing.T) {
	var j jar
	j.store([]string{"x=1; Domain=evil.example"}, mustURL(t, "https://courses.zju.edu.cn/"))
	if got := j.header(mustURL(t, "https://courses.zju.edu.cn/")); got != "" {
		t.Errorf("a cookie for another domain was sent: %q", got)
	}
}

func TestNetscapeExpiresDeletesACookie(t *testing.T) {
	var j jar
	at := mustURL(t, "https://courses.zju.edu.cn/")
	j.store([]string{"session=x; Expires=Thu, 01-Jan-1970 00:00:00 GMT"}, at)
	if got := j.header(at); got != "" {
		t.Errorf("header = %q, want the expired cookie gone", got)
	}
}

func TestMetaRefreshIsFollowedOnlyToHTTPSZJUHosts(t *testing.T) {
	base := mustURL(t, "https://courses.zju.edu.cn/a")
	meta := func(target string) string {
		return `<meta http-equiv="refresh" content="0;url=` + target + `">`
	}
	if got := metaRefreshTarget(meta("/user/index?a=1&amp;b=2"), base); got == nil || got.String() != "https://courses.zju.edu.cn/user/index?a=1&b=2" {
		t.Errorf("relative target = %v", got)
	}
	if got := metaRefreshTarget(meta("https://evil.example/"), base); got != nil {
		t.Errorf("off-site target followed: %v", got)
	}
	if got := metaRefreshTarget(meta("http://courses.zju.edu.cn/"), base); got != nil {
		t.Errorf("plain http target followed: %v", got)
	}
	if got := metaRefreshTarget(`<meta charset=utf-8>`, base); got != nil {
		t.Errorf("unrelated meta followed: %v", got)
	}
}

func TestOnlyZJUPagesMayBeOpened(t *testing.T) {
	for address, want := range map[string]bool{
		"https://courses.zju.edu.cn/course/1": true,
		"https://zju.edu.cn/":                 true,
		"http://courses.zju.edu.cn/":          false,
		"https://zju.edu.cn.evil.example/":    false,
		"https://evilzju.edu.cn/":             false,
		"not a url":                           false,
	} {
		if got := IsOpenableURL(address); got != want {
			t.Errorf("IsOpenableURL(%q) = %v, want %v", address, got, want)
		}
	}
}

// newTestSession returns a session whose requests all come from f.
func newTestSession(f http.RoundTripper) *Session { return NewSession(f) }

func TestSessionRefusesToFollowARedirectOffTheZJUDomain(t *testing.T) {
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return redirectReply(req, "https://evil.example/steal"), nil
	}))
	_, err := s.follow("https://courses.zju.edu.cn/user/index")
	if err == nil || !strings.Contains(err.Error(), "校外地址") {
		t.Errorf("follow error = %v, want a refusal", err)
	}
}

func TestSessionFollowsRedirectsBackToHTTPSOnly(t *testing.T) {
	var seen []string
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		seen = append(seen, req.URL.String())
		if req.URL.Path == "/start" {
			return redirectReply(req, "http://courses.zju.edu.cn/final"), nil
		}
		return htmlReply(req, "done"), nil
	}))
	result, err := s.follow("https://courses.zju.edu.cn/start")
	if err != nil {
		t.Fatal(err)
	}
	if result.url.String() != "https://courses.zju.edu.cn/final" || string(result.body) != "done" {
		t.Errorf("final page = %s %q", result.url, result.body)
	}
	if !slices.Equal(seen, []string{"https://courses.zju.edu.cn/start", "https://courses.zju.edu.cn/final"}) {
		t.Errorf("requests = %v", seen)
	}
}

func TestSessionStopsAfterTooManyRedirects(t *testing.T) {
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return redirectReply(req, "https://courses.zju.edu.cn/again"), nil
	}))
	if _, err := s.follow("https://courses.zju.edu.cn/"); err == nil || err.Error() != "跳转次数过多" {
		t.Errorf("error = %v", err)
	}
}

func TestSessionFollowsAMetaRefresh(t *testing.T) {
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		if req.URL.Path == "/" {
			return htmlReply(req, `<meta http-equiv="refresh" content="0;url=/home">`), nil
		}
		return htmlReply(req, "home"), nil
	}))
	result, err := s.follow("https://courses.zju.edu.cn/")
	if err != nil || string(result.body) != "home" {
		t.Errorf("result = %q, %v", result.body, err)
	}
}

func TestARedirectWithoutLocationIsAnError(t *testing.T) {
	s := newTestSession(roundTripFunc(func(req *http.Request) (*http.Response, error) {
		return reply(req, http.StatusFound, "text/html", ""), nil
	}))
	if _, err := s.follow("https://courses.zju.edu.cn/"); err == nil || !strings.Contains(err.Error(), "缺少 Location") {
		t.Errorf("error = %v", err)
	}
}

func TestDescribeExplainsTimeoutsAndNetworkFailures(t *testing.T) {
	if got := Describe(&url.Error{Op: "Get", URL: "x", Err: errors.New("no route")}); got != "网络请求失败：no route" {
		t.Errorf("network failure = %q", got)
	}
	if got := Describe(errors.New("plain")); got != "plain" {
		t.Errorf("other error = %q", got)
	}
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(req *http.Request) (*http.Response, error) { return f(req) }

// Deliberate difference: the old jar expired a cookie with an empty Max-Age.
// RFC 6265 says to ignore a Max-Age that is not a number.
func TestEmptyMaxAgeIsIgnored(t *testing.T) {
	var j jar
	at := mustURL(t, "https://courses.zju.edu.cn/")
	j.store([]string{"session=x; Max-Age="}, at)
	if got := j.header(at); got != "session=x" {
		t.Errorf("header = %q, want the cookie kept", got)
	}
}
