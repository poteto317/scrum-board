package kanban

import (
	"context"
	"testing"
)

func TestMemoryRepoBoardRevisionStartsAtZeroAndCountsUp(t *testing.T) {
	repo := fresh()
	rev, err := repo.BoardRevision(t.Context())
	if err != nil || rev != 0 {
		t.Fatalf("start: rev=%d err=%v", rev, err)
	}
	for want := int64(1); want <= 3; want++ {
		if err := repo.BumpBoardRevision(t.Context()); err != nil {
			t.Fatal(err)
		}
		if got, _ := repo.BoardRevision(t.Context()); got != want {
			t.Fatalf("after %d bumps: rev=%d", want, got)
		}
	}
	if repo.revisionBumps.Load() != 3 || repo.revisionReads.Load() != 4 {
		t.Fatalf("counters: bumps=%d reads=%d", repo.revisionBumps.Load(), repo.revisionReads.Load())
	}
}

func TestMemoryRepoBumpFailsOnCanceledContext(t *testing.T) {
	repo := fresh()
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := repo.BumpBoardRevision(ctx); err == nil {
		t.Fatal("a canceled context must fail the bump")
	}
}
