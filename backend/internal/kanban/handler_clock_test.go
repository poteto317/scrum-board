package kanban

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"strings"
	"testing"
	"time"
)

// Every time-dependent decision of a handler method reads h.now(), so WithClock reaches all of them.
// A behaviour test per call site would need its own fixture (login, API keys, rate limit, password
// age, export file name, ...), so this pins the rule once for every method: a handler method must not
// call time.Now itself. Only handler.now does, as the production fallback. It looks at calls inside
// handler methods only: a time.Now passed around as a value, or time read by other types (the
// repository layer, the Firebase verifier), is outside this rule.
func TestHandlerMethodsDoNotReadTheWallClock(t *testing.T) {
	t.Parallel()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	fset := token.NewFileSet()
	checked := 0
	for _, e := range entries {
		name := e.Name()
		if !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Recv == nil || fn.Body == nil || !isHandlerReceiver(fn.Recv.List[0].Type) {
				continue
			}
			checked++
			if fn.Name.Name == "now" {
				continue
			}
			ast.Inspect(fn.Body, func(n ast.Node) bool {
				call, ok := n.(*ast.CallExpr)
				if !ok {
					return true
				}
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok && sel.Sel.Name == "Now" {
					if pkg, ok := sel.X.(*ast.Ident); ok && pkg.Name == "time" {
						t.Errorf("%s: handler method %s calls time.Now(); use h.now()", fset.Position(call.Pos()), fn.Name.Name)
					}
				}
				return true
			})
		}
	}
	if checked < 50 {
		t.Fatalf("only %d handler methods found; the scan is not looking at the right files", checked)
	}
}

func isHandlerReceiver(expr ast.Expr) bool {
	if star, ok := expr.(*ast.StarExpr); ok {
		expr = star.X
	}
	id, ok := expr.(*ast.Ident)
	return ok && id.Name == "handler"
}

func TestHandlerClockDefaultsAndOverride(t *testing.T) {
	t.Parallel()
	// A handler built directly (as several tests do) is the production clock.
	if d := time.Since((handler{}).now()); d < 0 || d > time.Minute {
		t.Fatalf("zero handler now() is %v off the wall clock", d)
	}
	fixed := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	var h handler
	WithClock(func() time.Time { return fixed })(&h)
	if !h.now().Equal(fixed) {
		t.Fatalf("WithClock not applied: %v", h.now())
	}
	WithClock(nil)(&h)
	if !h.now().Equal(fixed) {
		t.Fatalf("WithClock(nil) must keep the current clock, got %v", h.now())
	}
}

func TestQuotaOrDefault(t *testing.T) {
	t.Parallel()
	for configured, want := range map[int64]int64{0: defaultMaxProjectAttachmentBytes, -5: defaultMaxProjectAttachmentBytes, 100: 100} {
		if got := quotaOrDefault(configured); got != want {
			t.Errorf("quotaOrDefault(%d) = %d, want %d", configured, got, want)
		}
	}
}

func TestLinkPreviewResolverRejectsMissingLookup(t *testing.T) {
	t.Parallel()
	defer func() {
		if recover() == nil {
			t.Fatal("want a panic for a nil lookup")
		}
	}()
	newLinkPreviewResolverWithClient(nil, nil)
}

// The fixed clock reaches the code that stamps what is stored: a login issues a session that expires
// SessionTTL after the handler's time, not after the wall clock.
func TestWithClockDrivesLoginSessionExpiry(t *testing.T) {
	t.Parallel()
	fixed := time.Date(2031, 2, 3, 4, 5, 6, 0, time.UTC)
	h := NewHandler(fresh(), WithClock(func() time.Time { return fixed }))
	w := requestAnon(h, "POST", "/api/auth/login", `{"loginName":"admin","password":"test-password"}`)
	if w.Code != 200 {
		t.Fatalf("login status=%d body=%s", w.Code, w.Body)
	}
	cookie := findSessionCookie(w)
	if cookie == nil {
		t.Fatal("no session cookie")
	}
	if want := fixed.Add(SessionTTL); !cookie.Expires.Equal(want) {
		t.Fatalf("cookie expires %v, want %v", cookie.Expires, want)
	}
}
