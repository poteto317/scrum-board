package kanban

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestClaudeKeyRefresh(t *testing.T) {
	repo := fresh()
	card, err := repo.CreateItem(t.Context(), ItemInput{ColumnID: 1, Title: "sample"})
	if err != nil {
		t.Fatal(err)
	}
	store := &testKeyStore{value: "sk-ant-sample-only"}
	var used string
	h := NewHandler(repo, WithClaudeKeyStore(store, func(key string) (ItemFormatter, ItemChatter, []ProjectChatModel) {
		used = key
		return &fakeFormatter{fn: ok("題", "本文")}, &fakeChatter{fn: func(context.Context, string, []ChatTurn) (string, int64, int64, error) { return "reply", 1, 1, nil }}, []ProjectChatModel{claudeModel(&fakeProjectChatter{fn: answers("reply", 1, 1)})}
	}))
	for _, tc := range []struct {
		path, body string
		status     int
	}{
		{"/api/items/proofread", `{"description":"draft"}`, 200},
		{"/api/items/refined", `{"title":"draft","description":"text"}`, 201},
		{aiChatPath(card.Number), `{"message":"draft"}`, 200},
		{projectChatPath(1), `{"message":"draft","provider":"claude"}`, 200},
	} {
		store.value += "x"
		w := request(h, "POST", tc.path, tc.body)
		if w.Code != tc.status || used != store.value {
			t.Errorf("%s status=%d", tc.path, w.Code)
		}
	}
	store.err = errors.New("unavailable")
	if w := request(h, "GET", "/api/ai/credits", ""); strings.Contains(w.Body.String(), "claude-test") {
		t.Fatal("stale client")
	}
}

func TestAIKeyRejectsSwappedCredentials(t *testing.T) {
	h := handler{
		claudeStore: &testKeyStore{value: " sk-sample-only "},
		openAIStore: &testKeyStore{value: " sk-ant-sample-only "},
		claudeClients: func(string) (ItemFormatter, ItemChatter, []ProjectChatModel) {
			t.Fatal("wrong key sent to Claude client")
			return nil, nil, nil
		},
		openAIModels: func(string) []ProjectChatModel { t.Fatal("wrong key sent to OpenAI client"); return nil },
	}
	h.withStoredClaude(t.Context()).withStoredOpenAI(t.Context())
}

func TestMySQLAIKeyLock(t *testing.T) {
	r := MySQLRepository{DB: mysqlTestDB(t, "")}
	release, err := r.lockAIKey(t.Context(), "claude")
	if err != nil {
		t.Fatal(err)
	}
	defer release()
	if release2, err := r.lockAIKey(t.Context(), "claude"); !errors.Is(err, errNamedLockBusy) {
		if release2 != nil {
			release2()
		}
		t.Fatal("no exclusion", err)
	}
	other, err := r.lockAIKey(t.Context(), "openai")
	if err != nil {
		t.Fatal(err)
	}
	other()
}
