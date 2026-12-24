package kanban

import (
	"errors"
	"testing"
)

func TestPlaceInColumn(t *testing.T) {
	one := projectColumns{{ID: 1, Name: "Todo"}, {ID: 2, Name: "Done"}, {ID: 3, Name: "QA"}}
	two := projectColumns{{ID: 11, Name: "Todo"}, {ID: 12, Name: "Done"}}
	for name, tc := range map[string]struct {
		target    projectColumns
		from      int64
		requested *int64
		want      int64
		changed   bool
		err       error
	}{
		"same name elsewhere":        {two, 2, nil, 12, false, nil},
		"no such name elsewhere":     {two, 3, nil, 11, true, nil},
		"asked for elsewhere":        {two, 2, new(int64(11)), 11, true, nil},
		"asked for, same name":       {two, 2, new(int64(12)), 12, false, nil},
		"a column of the old one":    {two, 2, new(int64(2)), 0, false, ErrColumn},
		"another one in the project": {one, 1, new(int64(3)), 3, true, nil},
		"the one it is in":           {one, 1, new(int64(1)), 1, false, nil},
	} {
		_, to, changed, err := placeInColumn(one, tc.target, tc.from, tc.requested)
		if to.ID != tc.want || changed != tc.changed || !errors.Is(err, tc.err) {
			t.Errorf("%s = column %d, changed %v, %v", name, to.ID, changed, err)
		}
	}
}

func TestProjectColumns(t *testing.T) {
	all := []Column{
		{ProjectID: 1, ID: 1, Name: "Todo"}, {ProjectID: 2, ID: 2, Name: "Todo", Position: 1}, {ProjectID: 2, ID: 3, Name: "QA"},
		{ProjectID: 3, ID: 4, Name: "Later", Position: 2}, {ProjectID: 3, ID: 5, Name: "Now", Position: 1},
	}
	two := columnsOf(all, 2)
	if len(two) != 2 {
		t.Fatalf("columns = %+v", two)
	}
	if _, err := two.byID(1); !errors.Is(err, ErrColumn) {
		t.Errorf("a column of another project = %v, want ErrColumn", err)
	}
	if c, err := two.byID(3); err != nil || c.Name != "QA" {
		t.Errorf("byID = %+v, %v", c, err)
	}
	if _, ok := two.byName("Now"); ok {
		t.Error("found a name of another project")
	}
	for _, tc := range []struct {
		project int64
		from    string
		want    int64
	}{
		{2, "qa", 3},   // the same name, without case
		{2, "Done", 2}, // Todo
		{3, "Done", 5}, // no Todo either: the first by position
	} {
		if c, err := columnsOf(all, tc.project).entry(tc.from); err != nil || c.ID != tc.want {
			t.Errorf("entry of project %d from %s = %+v, %v, want %d", tc.project, tc.from, c, err, tc.want)
		}
	}
	if _, err := columnsOf(all, 9).entry("Todo"); !errors.Is(err, ErrColumn) {
		t.Errorf("a project without columns = %v, want ErrColumn", err)
	}
}
