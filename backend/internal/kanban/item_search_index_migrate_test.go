package kanban

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/go-sql-driver/mysql"
)

// The existence check uses the name, the creation uses the DDL: they must be about the same index.
func TestItemSearchIndexDDLMatchesNameAndIsOnline(t *testing.T) {
	for _, index := range itemSearchIndexes {
		if !strings.Contains(index.ddl, "ADD INDEX "+index.name+" (") {
			t.Errorf("the DDL of %s does not add an index of that name: %s", index.name, index.ddl)
		}
		// Without these MySQL may silently copy the whole table (and block writes) instead of failing.
		if !strings.Contains(index.ddl, "ALGORITHM=INPLACE, LOCK=NONE") {
			t.Errorf("the DDL of %s does not demand an online ALTER: %s", index.name, index.ddl)
		}
	}
}

func TestIsDuplicateKeyNameError(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"duplicate key name", &mysql.MySQLError{Number: 1061, Message: "Duplicate key name 'idx'"}, true},
		{"wrapped duplicate key name", fmt.Errorf("add idx: %w", &mysql.MySQLError{Number: 1061}), true},
		{"duplicate entry is another error", &mysql.MySQLError{Number: 1062}, false},
		{"can't drop is another error", &mysql.MySQLError{Number: 1091}, false},
		{"plain error", errors.New("boom"), false},
		{"nil", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isDuplicateKeyNameError(tc.err); got != tc.want {
				t.Fatalf("isDuplicateKeyNameError(%v)=%v, want %v", tc.err, got, tc.want)
			}
		})
	}
}
