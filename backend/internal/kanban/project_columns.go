package kanban

import (
	"context"
	"database/sql"
	"slices"
	"strings"
)

// defaultColumnNames are the columns of a new project, in order.
var defaultColumnNames = []string{todoColumnName, "Doing", "Review", doneColumnName, closeColumnName}

// projectColumns are the columns of one project. Look a column up here and never in the list of
// every project: other projects have columns of the same name. Go lets any []Column pass for one, so
// always make it with columnsOf.
type projectColumns []Column

// newColumn also fills ProjectIDs, which only pages opened before the split read.
func newColumn(projectID, id int64, name string, position int) Column {
	return Column{ProjectID: projectID, ProjectIDs: []int64{projectID}, ID: id, Name: name, Position: position}
}

// columnsOf narrows all, which may hold the columns of every project, and keeps the order.
func columnsOf(all []Column, projectID int64) projectColumns {
	out := make(projectColumns, 0, len(defaultColumnNames))
	for _, c := range all {
		if c.ProjectID == projectID {
			out = append(out, c)
		}
	}
	return out
}

// byID is ErrColumn for a column of another project, like for one that does not exist.
func (cols projectColumns) byID(id int64) (Column, error) {
	i := slices.IndexFunc(cols, func(c Column) bool { return c.ID == id })
	if i < 0 {
		return Column{}, ErrColumn
	}
	return cols[i], nil
}

// byName ignores case, as the unique key of the names does.
func (cols projectColumns) byName(name string) (Column, bool) {
	i := slices.IndexFunc(cols, func(c Column) bool { return strings.EqualFold(c.Name, name) })
	if i < 0 {
		return Column{}, false
	}
	return cols[i], true
}

// entry is where an item arrives that was in a column called name in another project: the column of
// the same name, or Todo, or the first one.
func (cols projectColumns) entry(name string) (Column, error) {
	if c, ok := cols.byName(name); ok {
		return c, nil
	}
	if c, ok := cols.byName(todoColumnName); ok {
		return c, nil
	}
	if len(cols) == 0 {
		return Column{}, ErrColumn
	}
	return slices.MinFunc(cols, func(a, b Column) int { return a.Position - b.Position }), nil
}

// placeInColumn settles where an item of source goes: to requested, or else to where it arrives in
// target, its project after the change. changed tells whether that is another status: the column of
// the same name in another project is the same one, and the progress of the item did not change.
// Within a project another column always has another name.
func placeInColumn(source, target projectColumns, columnID int64, requested *int64) (from, to Column, changed bool, err error) {
	if from, err = source.byID(columnID); err != nil {
		return Column{}, Column{}, false, err
	}
	if requested != nil {
		to, err = target.byID(*requested)
	} else {
		to, err = target.entry(from.Name)
	}
	if err != nil {
		return Column{}, Column{}, false, err
	}
	return from, to, to.Name != from.Name, nil
}

// insertColumn also fills project_ids, which only older versions read.
func insertColumn(ctx context.Context, tx *sql.Tx, projectID int64, name string, position int) (int64, error) {
	res, err := tx.ExecContext(ctx, `INSERT INTO board_columns(project_id, project_ids, name, position) VALUES(?, JSON_ARRAY(?), ?, ?)`,
		projectID, projectID, name, position)
	if err != nil {
		return 0, dbError(err)
	}
	return res.LastInsertId()
}

func insertDefaultColumns(ctx context.Context, tx *sql.Tx, projectID int64) error {
	for i, name := range defaultColumnNames {
		if _, err := insertColumn(ctx, tx, projectID, name, i); err != nil {
			return err
		}
	}
	return nil
}
