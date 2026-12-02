package kanban

import (
	"context"
	"testing"
)

func TestProposalSourceImageIDsJSONReturnsStringForItemCreate(t *testing.T) {
	v, err := proposalSourceImageIDsJSON(ProposalKindItemCreate, nil)
	if err != nil {
		t.Fatal(err)
	}
	s, ok := v.(string)
	if !ok {
		t.Fatalf("want string for InterpolateParams safety, got %T", v)
	}
	if s != "[]" {
		t.Fatalf("got %q", s)
	}
	v, err = proposalSourceImageIDsJSON(ProposalKindItemCreate, []int64{3, 5})
	if err != nil {
		t.Fatal(err)
	}
	if s, ok = v.(string); !ok || s != "[3,5]" {
		t.Fatalf("got %#v", v)
	}
	v, err = proposalSourceImageIDsJSON(ProposalKindStatusChange, []int64{1})
	if err != nil || v != nil {
		t.Fatalf("non item_create want nil, got %#v err=%v", v, err)
	}
}

// L-748 / #250: mysqlTestDB applies InterpolateParams=true (ForServer). item_create must store.
func TestAppendProjectAITurnSourceImageIDsInterpolateParamsMySQL(t *testing.T) {
	repo, admin := mysqlConversationRepo(t)
	ctx := context.Background()
	if err := repo.InitializeProjectAIChat(ctx); err != nil {
		t.Fatal(err)
	}
	if _, err := repo.AppendProjectAITurn(ctx, 1, admin.ID, nil, ProjectAITurn{
		Title: "no-proposal", UserBody: "hi", AssistantBody: "hello",
	}); err != nil {
		t.Fatalf("no proposal: %v", err)
	}
	cid := proposalTurn(t, repo, 1, admin.ID, createDraft("#250"))
	list := assistantProposals(t, repo, 1, admin.ID, cid)
	if len(list) != 1 || list[0].Kind != ProposalKindItemCreate || list[0].SourceImageIDs == nil {
		t.Fatalf("item_create proposals=%+v", list)
	}
	if len(list[0].SourceImageIDs) != 0 {
		t.Fatalf("want empty source ids, got %v", list[0].SourceImageIDs)
	}
	statusCID := proposalTurn(t, repo, 1, admin.ID, ProjectAIProposalDraft{
		Kind: ProposalKindStatusChange, ItemNumber: ptrTo(int64(1)), ItemTitle: ptrTo("seed"),
		ColumnID: ptrTo(int64(2)), ColumnName: ptrTo("Doing"),
	})
	got := assistantProposals(t, repo, 1, admin.ID, statusCID)
	if len(got) != 1 || got[0].Kind != ProposalKindStatusChange || got[0].SourceImageIDs != nil {
		t.Fatalf("status_change proposals=%+v", got)
	}
}
