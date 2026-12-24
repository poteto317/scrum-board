package kanban

import (
	"strings"
	"testing"
)

func TestGitHubLinkAsksForTheAccount(t *testing.T) {
	o := newOAuthTest(t, oauthCases[0])
	if f := o.start(t, HandlerTestSessionID); !strings.Contains(f.target, "prompt=select_account") {
		t.Fatal(f.target)
	}
}

func TestGitHubAccountsRejectOtherSubjects(t *testing.T) {
	a := gitHubAccounts{fresh()}
	for _, subject := range []string{"", "x", "1.5", "99999999999999999999"} {
		if err := a.link(t.Context(), 1, subject); err != ErrNotFound {
			t.Fatal(subject, err)
		}
		if _, err := a.user(t.Context(), subject); err != ErrNotFound {
			t.Fatal(subject, err)
		}
	}
}
