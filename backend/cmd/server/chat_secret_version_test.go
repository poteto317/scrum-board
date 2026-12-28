package main

import (
	"context"
	"fmt"
	"google.golang.org/api/option"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestChatSecretPaths(t *testing.T) {
	const a = "projects/example/secrets/a"
	for _, b := range []string{a, "projects/123/secrets/a", "invalid"} {
		if checkChatSecrets(getenvFrom(map[string]string{"OPENAI_CHAT_SECRET": a, "ANTHROPIC_CHAT_SECRET": b})) == nil {
			t.Fatal("accepted overlapping or invalid paths")
		}
	}
	if err := checkChatSecrets(getenvFrom(map[string]string{"OPENAI_CHAT_SECRET": a, "ANTHROPIC_CHAT_SECRET": a + "b"})); err != nil {
		t.Fatal(err)
	}
}
func TestChatSecretUpdate(t *testing.T) {
	const path = "projects/test/secrets/keys"
	for _, tc := range []struct {
		latest, next int
		want         string
		fail         bool
	}{
		{404, 404, "", false}, {404, 200, "", true}, {403, 404, "", true}, {200, 404, "key", false}, {200, 200, "", true}, {200, 403, "", true},
	} {
		s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			code := tc.latest
			next := "1"
			if tc.latest == 200 {
				next = "8"
			}
			switch r.URL.Path {
			case "/v1/" + path + "/versions/latest:access":
			case "/v1/" + path + "/versions/" + next + ":access":
				code = tc.next
			default:
				t.Error("unexpected path")
			}
			w.WriteHeader(code)
			if code == 200 {
				fmt.Fprintf(w, `{"name":"%s/versions/7","payload":{"data":"a2V5"}}`, "projects/123/secrets/keys")
			}
		}))
		store := chatSecret{path, []option.ClientOption{option.WithEndpoint(s.URL + "/"), option.WithoutAuthentication()}}
		got, err := store.ReadForUpdate(context.Background())
		s.Close()
		if (err != nil) != tc.fail || got != tc.want {
			t.Errorf("latest=%d next=%d err=%v", tc.latest, tc.next, err)
		}
	}
}
