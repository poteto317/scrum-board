package kanban

import (
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"testing"
)

// recordingMux lists the routes registered on it as "METHOD /path<TAB>handler" lines. Each test owns
// its recorder, so nothing is shared between tests.
type recordingMux struct{ lines []string }

func (m *recordingMux) HandleFunc(pattern string, handler func(http.ResponseWriter, *http.Request)) {
	m.lines = append(m.lines, pattern+"\t"+routeHandlerName(handler))
}

// routeHandlerName is "handler.listUsers" for a method value and "inline" for a closure.
func routeHandlerName(fn func(http.ResponseWriter, *http.Request)) string {
	name := runtime.FuncForPC(reflect.ValueOf(fn).Pointer()).Name()
	name = name[strings.LastIndex(name, "/")+1:]
	name = strings.TrimPrefix(name, "kanban.")
	if rest, ok := strings.CutSuffix(name, "-fm"); ok {
		return rest
	}
	return "inline"
}

// registeredRoutes lists what registerAllRoutes registers, as sorted "METHOD /path<TAB>handler" lines.
func registeredRoutes() []string {
	rec := &recordingMux{}
	registerAllRoutes(rec, handler{repo: fresh()})
	sort.Strings(rec.lines)
	return rec.lines
}

const routesGolden = "testdata/routes.golden.txt"

// The registered routes (method, path and handler method) are fixed by a golden list, so moving the
// registration between files cannot drop, duplicate or re-wire a route unnoticed. It does not look
// inside the handlers: a wrong coverageHandler wiring or another closure for health is not detected.
// After adding or changing an API, regenerate the list:
//
//	UPDATE_ROUTES_GOLDEN=1 go test -run '^TestRoutes$' ./internal/kanban
func TestRoutes(t *testing.T) {
	t.Parallel()
	got := strings.Join(registeredRoutes(), "\n") + "\n"
	if os.Getenv("UPDATE_ROUTES_GOLDEN") == "1" {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(routesGolden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(routesGolden)
	if err != nil {
		t.Fatal(err)
	}
	if got != string(want) {
		t.Errorf("registered routes differ from %s (UPDATE_ROUTES_GOLDEN=1 regenerates it)\n%s", routesGolden, diffLines(string(want), got))
	}
}

// routes must build on a real ServeMux (a conflicting pattern panics at registration) and every
// registered pattern must be the one the mux picks for a request to it.
func TestRoutesResolveOnRealMux(t *testing.T) {
	t.Parallel()
	mux := routes(handler{repo: fresh()})
	wildcard := regexp.MustCompile(`\{[^}]+\}`)
	for _, line := range registeredRoutes() {
		pattern, _, _ := strings.Cut(line, "\t")
		method, path, _ := strings.Cut(pattern, " ")
		req := httptest.NewRequest(method, wildcard.ReplaceAllString(path, "x"), nil)
		if _, got := mux.Handler(req); got != pattern {
			t.Errorf("request for %q resolves to %q, want %q", pattern, got, pattern)
		}
	}
}

// diffLines lists the lines only in want ("-") and only in got ("+").
func diffLines(want, got string) string {
	count := map[string]int{}
	for _, l := range strings.Split(want, "\n") {
		count[l]--
	}
	for _, l := range strings.Split(got, "\n") {
		count[l]++
	}
	var out []string
	for l, n := range count {
		switch {
		case n < 0:
			out = append(out, "- "+l)
		case n > 0:
			out = append(out, "+ "+l)
		}
	}
	sort.Strings(out)
	return strings.Join(out, "\n")
}
