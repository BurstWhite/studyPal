// Package zju pulls the timetable, exams and coursework of a Zhejiang
// University student out of the university's web sites.
package zju

import (
	"errors"
	"fmt"
	"html"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"
)

const (
	userAgent      = "Mozilla/5.0 (Macintosh; Intel Mac OS X 10_15_7) AppleWebKit/537.36 (KHTML, like Gecko) Chrome/126.0.0.0 Safari/537.36"
	requestTimeout = 10 * time.Second
	maxHops        = 15
)

type cookie struct {
	name, value string
	domain      string // lower-case host, without a leading dot
	hostOnly    bool   // no Domain attribute: binds to one host
	path        string
}

// jar tracks cookies per domain and path. net/http/cookiejar is not used because
// it limits a cookie without a Path attribute to the directory that set it,
// while the school's sites expect such a cookie on the whole host.
type jar struct{ cookies []cookie }

// store records the Set-Cookie headers of a response received from u.
func (j *jar) store(headers []string, u *url.URL) {
	for _, header := range headers {
		pair, attributes, _ := strings.Cut(header, ";")
		name, value, ok := strings.Cut(pair, "=")
		name = strings.TrimSpace(name)
		if !ok || name == "" {
			continue
		}
		c := cookie{name: name, value: strings.TrimSpace(value),
			domain: strings.ToLower(u.Hostname()), hostOnly: true, path: "/"}
		expired := c.value == ""
		for _, attribute := range strings.Split(attributes, ";") {
			key, setting, _ := strings.Cut(attribute, "=")
			setting = strings.TrimSpace(setting)
			switch strings.ToLower(strings.TrimSpace(key)) {
			case "domain":
				if setting != "" {
					c.domain, c.hostOnly = strings.ToLower(strings.TrimPrefix(setting, ".")), false
				}
			case "path":
				if strings.HasPrefix(setting, "/") {
					c.path = setting
				}
			case "max-age":
				if seconds, err := strconv.Atoi(setting); err == nil && seconds <= 0 {
					expired = true
				}
			case "expires":
				if at, err := parseExpires(setting); err == nil && !at.After(time.Now()) {
					expired = true
				}
			}
		}
		kept := j.cookies[:0:0]
		for _, other := range j.cookies {
			if other.name != c.name || other.domain != c.domain || other.path != c.path {
				kept = append(kept, other)
			}
		}
		if !expired {
			kept = append(kept, c)
		}
		j.cookies = kept
	}
}

// parseExpires reads an Expires date, also in Netscape's format, which older
// servers still send and http.ParseTime does not know.
func parseExpires(text string) (time.Time, error) {
	if at, err := http.ParseTime(text); err == nil {
		return at, nil
	}
	return time.Parse("Mon, 02-Jan-2006 15:04:05 MST", text)
}

func (j *jar) matching(u *url.URL) []cookie {
	name, path := strings.ToLower(u.Hostname()), u.Path
	if path == "" {
		path = "/"
	}
	var found []cookie
	for _, c := range j.cookies {
		domainOK := name == c.domain || (!c.hostOnly && strings.HasSuffix(name, "."+c.domain))
		pathOK := path == c.path || strings.HasPrefix(path, strings.TrimSuffix(c.path, "/")+"/")
		if domainOK && pathOK {
			found = append(found, c)
		}
	}
	return found
}

// header is the Cookie request header for u, or "" when none apply.
func (j *jar) header(u *url.URL) string {
	var pairs []string
	for _, c := range j.matching(u) {
		pairs = append(pairs, c.name+"="+c.value)
	}
	return strings.Join(pairs, "; ")
}

func (j *jar) has(name, address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	for _, c := range j.matching(u) {
		if c.name == name {
			return true
		}
	}
	return false
}

func isZjuHost(name string) bool {
	name = strings.ToLower(name)
	return name == "zju.edu.cn" || strings.HasSuffix(name, ".zju.edu.cn")
}

// IsOpenableURL reports whether address is a page of the university's own
// sites; only those may be handed to the browser.
func IsOpenableURL(address string) bool {
	u, err := url.Parse(address)
	return err == nil && u.Scheme == "https" && isZjuHost(u.Hostname())
}

var (
	metaTag     = regexp.MustCompile(`(?i)<meta\b[^>]*>`)
	refreshAttr = regexp.MustCompile(`(?i)http-equiv\s*=\s*["']?refresh`)
	refreshURL  = regexp.MustCompile(`(?i)url\s*=\s*["']?([^"' >;]+)`)
)

// metaRefreshTarget finds the target of an HTML meta refresh, if any.
func metaRefreshTarget(body string, base *url.URL) *url.URL {
	for _, tag := range metaTag.FindAllString(body, -1) {
		if !refreshAttr.MatchString(tag) {
			continue
		}
		// Decode entities first: the ";" of "&amp;" would otherwise end the URL.
		match := refreshURL.FindStringSubmatch(strings.ReplaceAll(tag, "&amp;", "&"))
		if match == nil {
			continue
		}
		if u, err := base.Parse(match[1]); err == nil && u.Scheme == "https" && isZjuHost(u.Hostname()) {
			return u
		}
	}
	return nil
}

// Session is a cookie-aware HTTP client for the ZJU sites. Their single
// sign-on hands sessions over through chains of redirects across subdomains,
// so each hop is requested by hand.
type Session struct {
	client *http.Client
	jar    jar
}

// NewSession starts with no cookies.
func NewSession(transport http.RoundTripper) *Session {
	return &Session{client: &http.Client{
		Transport:     transport,
		Timeout:       requestTimeout,
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

type page struct {
	status int
	header http.Header
	body   []byte
	url    *url.URL // what produced this response
}

func (p page) ok() bool         { return p.status >= 200 && p.status < 300 }
func (p page) redirected() bool { return p.status >= 300 && p.status < 400 }

// rejected reports whether the site no longer accepts the session.
func (p page) rejected() bool { return p.status == 401 || p.status == 403 || p.redirected() }

// request performs exactly one request, without following redirects. A nil
// form means GET.
func (s *Session) request(address string, form url.Values, headers map[string]string) (page, error) {
	method, body := http.MethodGet, io.Reader(nil)
	if form != nil {
		method, body = http.MethodPost, strings.NewReader(form.Encode())
	}
	request, err := http.NewRequest(method, address, body)
	if err != nil {
		return page{}, err
	}
	if form != nil {
		request.Header.Set("Content-Type", "application/x-www-form-urlencoded; charset=utf-8")
	}
	for key, value := range headers {
		request.Header.Set(key, value)
	}
	request.Header.Set("User-Agent", userAgent)
	if cookies := s.jar.header(request.URL); cookies != "" {
		request.Header.Set("Cookie", cookies)
	}
	response, err := s.client.Do(request)
	if err != nil {
		return page{}, err
	}
	defer response.Body.Close()
	s.jar.store(response.Header.Values("Set-Cookie"), request.URL)
	data, err := io.ReadAll(response.Body)
	return page{response.StatusCode, response.Header, data, request.URL}, err
}

// follow GETs address and follows HTTP redirects and meta refreshes until a
// final page is reached. Redirects off the ZJU domain are refused so session
// cookies and tickets are never sent elsewhere.
func (s *Session) follow(address string) (page, error) {
	for hop := 0; hop < maxHops; hop++ {
		result, err := s.request(address, nil, nil)
		if err != nil {
			return page{}, err
		}
		var next *url.URL
		if result.redirected() {
			location := result.header.Get("Location")
			if location == "" {
				return page{}, fmt.Errorf("HTTP %d 跳转缺少 Location", result.status)
			}
			if next, err = result.url.Parse(location); err != nil {
				return page{}, err
			}
			// Some services redirect back over plain http; stay on https.
			next.Scheme = "https"
		} else if result.ok() {
			next = metaRefreshTarget(string(result.body), result.url)
		}
		if next == nil {
			return result, nil
		}
		if !isZjuHost(next.Hostname()) {
			return page{}, fmt.Errorf("拒绝跳转到校外地址 %s", next.Hostname())
		}
		address = next.String()
	}
	return page{}, errors.New("跳转次数过多")
}

// IsTimeout reports whether a request failed for taking too long.
func IsTimeout(err error) bool {
	var timeout interface{ Timeout() bool }
	return errors.As(err, &timeout) && timeout.Timeout()
}

// Describe turns a failure into a message for the user.
func Describe(err error) string {
	if IsTimeout(err) {
		return "请求超时，请检查网络"
	}
	var failed *url.Error
	if errors.As(err, &failed) {
		return "网络请求失败：" + failed.Err.Error()
	}
	return err.Error()
}

var (
	anyTag     = regexp.MustCompile(`<[^>]*>`)
	whitespace = regexp.MustCompile(`\s+`)
)

func stripTags(text string) string {
	text = strings.ReplaceAll(anyTag.ReplaceAllString(text, ""), "&nbsp;", " ")
	return strings.TrimSpace(whitespace.ReplaceAllString(html.UnescapeString(text), " "))
}
