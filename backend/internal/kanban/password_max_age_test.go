package kanban

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

func TestUserPasswordExpired(t *testing.T) {
	now := time.Date(2026, 6, 1, 12, 0, 0, 0, time.UTC)
	u := User{PasswordChangedAt: now.Add(-91 * 24 * time.Hour)}
	if !UserPasswordExpired(u, 90, now) {
		t.Fatal("want expired")
	}
	u.PasswordChangedAt = now.Add(-89 * 24 * time.Hour)
	if UserPasswordExpired(u, 90, now) {
		t.Fatal("want not expired")
	}
	if UserPasswordExpired(u, 0, now) {
		t.Fatal("zero max age disables check")
	}
}

func TestMePasswordExpiredHandler(t *testing.T) {
	repo := fresh()
	now := time.Now().UTC()
	repo.users[0].PasswordChangedAt = now.Add(-120 * 24 * time.Hour)
	repo.settings.PasswordMaxAgeDays = 90
	h := NewHandler(repo)
	w := request(h, "GET", "/api/auth/me", "")
	if w.Code != 200 {
		t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
	}
	var pub UserPublic
	if err := json.Unmarshal(w.Body.Bytes(), &pub); err != nil {
		t.Fatal(err)
	}
	if !pub.PasswordExpired {
		t.Fatalf("want passwordExpired: %+v", pub)
	}
}

func TestPatchPasswordMaxAgeDaysMySQL(t *testing.T) {
	db := mysqlTestDB(t, "")
	r := MySQLRepository{DB: db}
	ctx := context.Background()
	days := 30
	settings, _, err := r.PatchBoardSettings(ctx, BoardSettingsPatch{PasswordMaxAgeDays: &days}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if settings.PasswordMaxAgeDays != 30 {
		t.Fatalf("settings=%+v", settings)
	}
	disabled := 0
	settings, _, err = r.PatchBoardSettings(ctx, BoardSettingsPatch{PasswordMaxAgeDays: &disabled}, 0)
	if err != nil {
		t.Fatal(err)
	}
	if settings.PasswordMaxAgeDays != 0 {
		t.Fatalf("settings=%+v", settings)
	}
}