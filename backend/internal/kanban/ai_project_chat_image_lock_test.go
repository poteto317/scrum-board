package kanban

import (
	"database/sql"
	"errors"
	"testing"
)

func TestCreateProjectAIChatImageReportsABusyLockAsItsOwnError(t *testing.T) {
	db := sql.OpenDB(&lockFakeConnector{busy: true})
	defer db.Close()
	_, err := MySQLRepository{DB: db}.CreateProjectAIChatImage(t.Context(), 1, 1, "image/png", pngBytes())
	if !errors.Is(err, errProjectAIChatImageBusy) {
		t.Fatalf("err = %v, want errProjectAIChatImageBusy", err)
	}
}
