package kanban

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"sync"
	"time"
)

const (
	prTitleAPITimeout = 2 * time.Second
	// How long a caller waits for the answer when there is no title to serve, and how long a fetch
	// waits for a slot. Both are separate from the request time.
	prTitleFirstWait  = 3 * time.Second
	prTitleSlotWait   = 4 * time.Second
	prTitleUserAgent  = "scrum-board-kanban"
	githubPullAPIBase = "https://api.github.com/repos/"
	// Shared cap: POST /api/pr-titles body size and attachPRTitles enrichment.
	maxPRTitleBatch = 50
)

func pullNumberFromPRURL(url string) (string, bool) {
	const prefix = "/pull/"
	i := strings.LastIndex(url, prefix)
	if i < 0 {
		return "", false
	}
	num := url[i+len(prefix):]
	if num == "" || num[0] == '0' {
		return "", false
	}
	for _, c := range num {
		if c < '0' || c > '9' {
			return "", false
		}
	}
	return num, true
}

// FallbackPRTitle returns owner/repo#n for a GitHub PR URL. Never returns the full URL.
func FallbackPRTitle(url string) string {
	if !validPRURL(url) {
		return "#"
	}
	parts := prURLPattern.FindStringSubmatch(url)
	if len(parts) != 3 {
		return "#"
	}
	owner, repo := parts[1], parts[2]
	num, ok := pullNumberFromPRURL(url)
	if !ok {
		return fmt.Sprintf("%s/%s#?", owner, repo)
	}
	return fmt.Sprintf("%s/%s#%s", owner, repo, num)
}

// PRTitleResolver fetches PR titles from the GitHub API (see titleCache for how they are kept).
//
// A title GitHub reports as private is not given out: the token may read it, but the people who see the
// label may not. The answer that says so, or that the PR is gone, also drops the last title.
type PRTitleResolver struct {
	titleCache
	client *http.Client
	token  string
}

// NewPRTitleResolver builds a resolver. rt nil uses DefaultTransport.
// token empty falls back to GITHUB_TOKEN env (tests); production should pass getenv from wiring.
func NewPRTitleResolver(rt http.RoundTripper, token ...string) *PRTitleResolver {
	if rt == nil {
		rt = http.DefaultTransport
	}
	tok := ""
	if len(token) > 0 {
		tok = strings.TrimSpace(token[0])
	} else {
		tok = strings.TrimSpace(os.Getenv("GITHUB_TOKEN"))
	}
	return &PRTitleResolver{
		titleCache: newTitleCache(titleCacheOptions{
			slotWait:     prTitleSlotWait,
			fetchTimeout: prTitleAPITimeout,
			firstWait:    prTitleFirstWait,
		}),
		client: &http.Client{Timeout: prTitleAPITimeout, Transport: rt},
		token:  tok,
	}
}

type githubPullResponse struct {
	Title string `json:"title"`
	Base  struct {
		Repo struct {
			Private bool `json:"private"`
		} `json:"repo"`
	} `json:"base"`
}

// Resolve returns the PR title or FallbackPRTitle; never empty for valid PR URLs.
func (r *PRTitleResolver) Resolve(ctx context.Context, prURL string, allow fetchAllowance) string {
	fallback := FallbackPRTitle(prURL)
	if !validPRURL(prURL) {
		return fallback
	}
	return r.resolve(ctx, prURL, fallback, allow, func(ctx context.Context) (string, titleOutcome) {
		return r.fetch(ctx, prURL)
	})
}

// fetch asks GitHub for the title.
func (r *PRTitleResolver) fetch(ctx context.Context, prURL string) (string, titleOutcome) {
	parts := prURLPattern.FindStringSubmatch(prURL)
	if len(parts) != 3 {
		return "", titleFailed
	}
	num, ok := pullNumberFromPRURL(prURL)
	if !ok {
		return "", titleFailed
	}
	owner, repo := parts[1], parts[2]
	apiURL := githubPullAPIBase + owner + "/" + repo + "/pulls/" + num

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
	if err != nil {
		return "", titleFailed
	}
	req.Header.Set("User-Agent", prTitleUserAgent)
	if r.token != "" {
		req.Header.Set("Authorization", "Bearer "+r.token)
	}

	res, err := r.client.Do(req)
	if err != nil {
		return "", titleFailed
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, res.Body)
		if res.StatusCode == http.StatusNotFound {
			return "", titleHidden
		}
		return "", titleFailed
	}
	var body githubPullResponse
	if err := json.NewDecoder(io.LimitReader(res.Body, 64*1024)).Decode(&body); err != nil {
		return "", titleFailed
	}
	if body.Base.Repo.Private {
		return "", titleHidden
	}
	title := strings.TrimSpace(body.Title)
	if title == "" {
		return "", titleFailed
	}
	return title, titleFound
}

// prTitleSource resolves PR titles for one caller. Without a resolver there are only the fallbacks.
type prTitleSource struct {
	resolver *PRTitleResolver
	allow    fetchAllowance
}

func (s prTitleSource) label(ctx context.Context, url string) string {
	if s.resolver == nil {
		return FallbackPRTitle(url)
	}
	return s.resolver.Resolve(ctx, url, s.allow)
}

// labels resolves the labels of urls concurrently (the cache bounds the GitHub requests), keeping their order.
func (s prTitleSource) labels(ctx context.Context, urls []string) []string {
	labels := make([]string, len(urls))
	var wg sync.WaitGroup
	for i, u := range urls {
		wg.Add(1)
		go func(i int, u string) {
			defer wg.Done()
			labels[i] = s.label(ctx, u)
		}(i, u)
	}
	wg.Wait()
	return labels
}

func attachPRTitles(ctx context.Context, source prTitleSource, item *Item) {
	if len(item.PRURLs) == 0 {
		item.PRTitles = []string{}
		return
	}
	limit := len(item.PRURLs)
	if limit > maxPRTitleBatch {
		limit = maxPRTitleBatch
	}
	titles := source.labels(ctx, item.PRURLs[:limit])
	for i := limit; i < len(item.PRURLs); i++ {
		titles = append(titles, FallbackPRTitle(item.PRURLs[i]))
	}
	item.PRTitles = titles
}
