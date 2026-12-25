package kanban

import (
	"context"
	"html"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

func stripHTMLSpace(s string) string {
	return strings.Join(strings.FieldsFunc(s, unicode.IsSpace), " ")
}

const (
	// How long a link waits for a slot, for DNS and the page, and for both together. The last is below the
	// time limit of a request.
	linkPreviewSlotWait     = 8 * time.Second
	linkPreviewFetchTimeout = 5 * time.Second
	linkPreviewFirstWait    = 12 * time.Second

	linkPreviewMaxBody       = 512 << 10
	linkPreviewMaxTitleRunes = 200
	linkPreviewUserAgent     = "scrum-board-link-preview"
)

var (
	reOGTitle      = regexp.MustCompile(`(?is)<meta[^>]+property=["']og:title["'][^>]*content=["']([^"']*)["'][^>]*>`)
	reOGTitleAlt   = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]*property=["']og:title["'][^>]*>`)
	reTwitterTitle = regexp.MustCompile(`(?is)<meta[^>]+name=["']twitter:title["'][^>]*content=["']([^"']*)["'][^>]*>`)
	reTwitterAlt   = regexp.MustCompile(`(?is)<meta[^>]+content=["']([^"']*)["'][^>]*name=["']twitter:title["'][^>]*>`)
	reHTMLTitle    = regexp.MustCompile(`(?is)<title[^>]*>(.*?)</title>`)
)

// LinkPreviewResolver fetches HTML titles with an SSRF-safe client (see titleCache for how they are kept).
type LinkPreviewResolver struct {
	titleCache
	client   *http.Client
	lookupIP ipLookupFunc
	logf     func(format string, args ...any) // optional; must not log response bodies
}

func NewLinkPreviewResolver() *LinkPreviewResolver {
	return newLinkPreviewResolver(net.DefaultResolver.LookupIP)
}

// newLinkPreviewResolver is the production assembly: one lookup serves URL validation and the HTTP
// client's dial and redirect checks.
func newLinkPreviewResolver(lookup ipLookupFunc) *LinkPreviewResolver {
	return newLinkPreviewResolverWithClient(newLinkPreviewHTTPClient(lookup), lookup)
}

// newLinkPreviewResolverWithClient needs a lookup: it is the one the resolver validates URLs with, so
// a missing one panics at construction instead of falling back to the real DNS in a test.
func newLinkPreviewResolverWithClient(c *http.Client, lookup ipLookupFunc) *LinkPreviewResolver {
	if lookup == nil {
		panic("kanban: link preview resolver needs a lookup")
	}
	if c == nil {
		c = newLinkPreviewHTTPClient(lookup)
	}
	return &LinkPreviewResolver{
		titleCache: newTitleCache(titleCacheOptions{
			slotWait:         linkPreviewSlotWait,
			fetchTimeout:     linkPreviewFetchTimeout,
			firstWait:        linkPreviewFirstWait,
			waitAfterFailure: true, // a page asks once, when it opens
		}),
		client:   c,
		lookupIP: lookup,
		logf:     func(string, ...any) {},
	}
}

func sanitizeLinkPreviewTitle(raw string) string {
	s := html.UnescapeString(raw)
	s = stripHTMLSpace(s)
	if s == "" {
		return ""
	}
	runes := []rune(s)
	if len(runes) > linkPreviewMaxTitleRunes {
		runes = runes[:linkPreviewMaxTitleRunes]
	}
	return string(runes)
}

func extractLinkPreviewTitle(htmlBody string) string {
	for _, re := range []*regexp.Regexp{reOGTitle, reOGTitleAlt, reTwitterTitle, reTwitterAlt, reHTMLTitle} {
		m := re.FindStringSubmatch(htmlBody)
		if len(m) < 2 {
			continue
		}
		if t := sanitizeLinkPreviewTitle(m[1]); t != "" {
			return t
		}
	}
	return ""
}

func contentTypeAllowsHTML(ct string) bool {
	ct = strings.ToLower(ct)
	return strings.Contains(ct, "text/html") ||
		strings.Contains(ct, "+html") ||
		strings.Contains(ct, "xhtml+xml")
}

// Resolve returns the title of the page, or false.
func (r *LinkPreviewResolver) Resolve(ctx context.Context, rawURL string, allow fetchAllowance) (string, bool) {
	u, err := parseLinkPreviewURL(rawURL)
	if err != nil {
		return "", false
	}
	key := strings.TrimSpace(rawURL)
	title := r.resolve(ctx, key, "", allow, func(ctx context.Context) (string, titleOutcome) {
		return r.fetch(ctx, u)
	})
	return title, title != ""
}

// linkPreviewSource resolves links for one caller. Without a resolver there are no titles.
type linkPreviewSource struct {
	resolver *LinkPreviewResolver
	allow    fetchAllowance
}

func (s linkPreviewSource) title(ctx context.Context, url string) (string, bool) {
	if s.resolver == nil {
		return "", false
	}
	return s.resolver.Resolve(ctx, url, s.allow)
}

// fetch asks the page for its title. The check of the address belongs here, not before the limit: a caller
// without an allowance must not cause DNS requests either.
func (r *LinkPreviewResolver) fetch(ctx context.Context, u *url.URL) (string, titleOutcome) {
	if err := ensureLinkPreviewHostPublic(ctx, r.lookupIP, u); err != nil {
		return "", titleFailed
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		r.logf("link preview request build failed")
		return "", titleFailed
	}
	req.Header.Set("User-Agent", linkPreviewUserAgent)
	req.Header.Set("Accept", "text/html,application/xhtml+xml")

	res, err := r.client.Do(req)
	if err != nil {
		r.logf("link preview fetch failed")
		return "", titleFailed
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		r.logf("link preview status %d", res.StatusCode)
		return "", titleFailed
	}
	if !contentTypeAllowsHTML(res.Header.Get("Content-Type")) {
		return "", titleFailed
	}
	limited := io.LimitReader(res.Body, linkPreviewMaxBody+1)
	body, err := io.ReadAll(limited)
	if err != nil {
		r.logf("link preview body read failed")
		return "", titleFailed
	}
	if len(body) > linkPreviewMaxBody {
		body = body[:linkPreviewMaxBody]
	}
	title := extractLinkPreviewTitle(string(body))
	if title == "" || !utf8.ValidString(title) {
		return "", titleFailed
	}
	return title, titleFound
}
